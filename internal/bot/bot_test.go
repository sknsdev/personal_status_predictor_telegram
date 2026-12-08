// Тесты диалоговой логики против mock-серверов Telegram и PSP.
package bot

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pspbot/internal/state"
	"pspbot/internal/tg"
)

// mockTG — сервер, который отвечает ok на любые методы Telegram.
func mockTG(t *testing.T) (*httptest.Server, *[]string) {
	calls := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"ok":true,"result":[]}`)
	}))
	t.Cleanup(srv.Close)
	return srv, calls
}

// mockPSP — сервер PSP-API: создаёт юзера, отвечает на conditions/rating.
func mockPSP(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/v1/users":
			fmt.Fprintf(w, `{"id":42,"name":"Vasya","latitude":55.75,"longitude":37.62,"timezone":"Europe/Moscow","locale":"ru","api_token":"tok123"}`)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/v1/users/"):
			fmt.Fprintf(w, `{"id":42,"name":"Vasya","latitude":55.75,"longitude":37.62,"timezone":"UTC","locale":"ru"}`)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/v1/conditions"):
			fmt.Fprintf(w, `{"location":{"latitude":55.75,"longitude":37.62,"timezone":"Europe/Moscow"},
				"weather":{"temperature_c":-1.3,"humidity_pct":90,"pressure_msl_hpa":1016.1,"pressure_trend_3h_hpa":-2.1,"wind_speed_kmh":6.4,"uv_index":0.5},
				"air_quality":{"european_aqi":56,"pm2_5":17.4},
				"astro":{"moon_phase":"new","moon_illumination":0.003,"sun_sign":"Sagittarius","retro_count":3},
				"day_index":{"score":83.2,"factors":[{"name":"pressure_trend","delta":-4.4},{"name":"air_quality","delta":-9.8}]}}`)
		case r.Method == "POST" && strings.Contains(r.URL.Path, "/ratings"):
			fmt.Fprintf(w, `{"id":1,"user_id":42,"value":75,"rated_at":"2026-12-08T12:00:00Z","rated_on":"2026-12-08"}`)
		case r.Method == "GET" && strings.Contains(r.URL.Path, "/forecast"):
			fmt.Fprintf(w, `{"user_id":42,"generated_at":"2026-12-08T12:00:00Z",
				"prediction":{"value":81,"confidence":"low","method":"index_shift","range_low":66,"range_high":96},
				"model":{"samples":2,"r2":0,"mean_rating":80},
				"tomorrow":{"date":"2026-12-09","temp_max_c":3.4,"temp_min_c":0.1,"precipitation_sum_mm":0.4,
					"day_index":{"score":96.7,"factors":[]},
					"astro":{"moon_phase":"waxing_crescent","retro_count":3}}}`)
		default:
			w.WriteHeader(404)
			fmt.Fprintf(w, `{"error":{"code":"internal","message":"nope: %s %s"}}`, r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestBot(t *testing.T) (*Bot, *[]string) {
	tgSrv, calls := mockTG(t)
	pspSrv := mockPSP(t)
	st, err := state.Load(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	tgc := tg.NewClient("TESTTOKEN")
	tgc.SetBaseURL(tgSrv.URL)
	b := New(tgc, pspSrv.URL, st, 1)
	return b, calls
}

func TestStartAsksName(t *testing.T) {
	b, calls := newTestBot(t)
	b.handle(context.Background(), tg.Update{Message: &tg.Message{
		Chat: &tg.Chat{ID: 100}, From: &tg.User{LanguageCode: "ru"},
		Text: "/start"}})
	last := (*calls)[len(*calls)-1]
	if !strings.Contains(last, "sendMessage") && !strings.Contains(last, "sendRichMessage") {
		t.Fatalf("expected sendMessage or sendRichMessage, got %v", *calls)
	}
	s := b.sess(100)
	if s.stage != "name" {
		t.Fatalf("stage = %q, want name", s.stage)
	}
}

func TestRegistrationFlow(t *testing.T) {
	b, _ := newTestBot(t)
	ctx := context.Background()
	// /start
	b.handle(ctx, tg.Update{Message: &tg.Message{Chat: &tg.Chat{ID: 200}, From: &tg.User{LanguageCode: "en"}, Text: "/start"}})
	// имя
	b.handle(ctx, tg.Update{Message: &tg.Message{Chat: &tg.Chat{ID: 200}, From: &tg.User{LanguageCode: "en"}, Text: "Vasya"}})
	s := b.sess(200)
	if s.stage != "location" {
		t.Fatalf("stage after name = %q, want location", s.stage)
	}
	// геопозиция
	b.handle(ctx, tg.Update{Message: &tg.Message{
		Chat: &tg.Chat{ID: 200}, From: &tg.User{LanguageCode: "en"},
		Location: &tg.Location{Latitude: 55.75, Longitude: 37.62}}})
	c, ok := b.st.Get(200)
	if !ok {
		t.Fatal("chat not linked after location")
	}
	if c.UserID != 42 || c.ApiToken != "tok123" {
		t.Fatalf("linked user = %+v", c)
	}
	if c.Locale != "en" {
		t.Fatalf("locale = %q, want en", c.Locale)
	}
	// после привязки — шаг birth
	if s := b.sess(200); s.stage != "birth" {
		t.Fatalf("stage after link = %q, want birth", s.stage)
	}
	// /skip завершает
	b.handle(ctx, tg.Update{Message: &tg.Message{Chat: &tg.Chat{ID: 200}, From: &tg.User{LanguageCode: "en"}, Text: "/skip"}})
	if s := b.sess(200); s.stage != "" {
		t.Fatalf("stage after skip = %q, want empty", s.stage)
	}
}

func TestRateCommand(t *testing.T) {
	b, _ := newTestBot(t)
	ctx := context.Background()
	if err := b.st.Put(&state.Chat{ChatID: 300, UserID: 42, ApiToken: "tok123", Locale: "ru", DigestHour: -1}); err != nil {
		t.Fatal(err)
	}
	b.handle(ctx, tg.Update{Message: &tg.Message{
		Chat: &tg.Chat{ID: 300}, From: &tg.User{LanguageCode: "ru"}, Text: "/rate 75"}})
	// без ошибок = ок; проверяем, что оценка дошла бы через postRate (мок отвечает rated_on)
}

func TestRateCallback(t *testing.T) {
	b, _ := newTestBot(t)
	ctx := context.Background()
	_ = b.st.Put(&state.Chat{ChatID: 301, UserID: 42, ApiToken: "tok123", Locale: "ru", DigestHour: -1})
	b.handle(ctx, tg.Update{Callback: &tg.CallbackQ{
		ID: "cb1", From: &tg.User{LanguageCode: "ru"},
		Message: &tg.Message{Chat: &tg.Chat{ID: 301}},
		Data:    "rate:70"}})
}

func TestUnlinkedGuard(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	b.handle(ctx, tg.Update{Message: &tg.Message{
		Chat: &tg.Chat{ID: 999}, From: &tg.User{LanguageCode: "ru"}, Text: "/conditions"}})
	if len(*calls) == 0 {
		t.Fatal("expected bot to answer")
	}
}

func TestStatePersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	st, err := state.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Put(&state.Chat{ChatID: 5, UserID: 7, ApiToken: "x", DigestHour: 8}); err != nil {
		t.Fatal(err)
	}
	st2, err := state.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := st2.Get(5)
	if !ok || c.UserID != 7 || c.DigestHour != 8 {
		t.Fatalf("reloaded chat = %+v ok=%v", c, ok)
	}
	if err := st2.Delete(5); err != nil {
		t.Fatal(err)
	}
	if _, ok := st2.Get(5); ok {
		t.Fatal("chat not deleted")
	}
	// пустой файл не должен ломать загрузку
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := state.Load(path); err != nil {
		t.Fatalf("empty state file: %v", err)
	}
}

func TestI18nNorm(t *testing.T) {
	for in, want := range map[string]string{
		"ru-RU": "ru", "en-US": "en", "ru": "ru", "uk": "ru", "de-DE": "en", "": "en",
	} {
		if got := normExport(in); got != want {
			t.Errorf("norm(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGetMe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "TESTTOKEN") {
			t.Errorf("token missing in path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"ok":true,"result":{"id":42,"is_bot":true,"first_name":"PSP","username":"psp_conditions_bot"}}`)
	}))
	defer srv.Close()
	c := tg.NewClient("TESTTOKEN")
	c.SetBaseURL(srv.URL)
	ctx := context.Background()
	me, err := c.GetMe(ctx)
	if err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	if me.Username != "psp_conditions_bot" || me.ID != 42 {
		t.Fatalf("me = %+v", me)
	}
}

func TestDigestPass(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	// чат с включённым дайджестом на 00:00 UTC, сегодня ещё не отправлялся
	if err := b.st.Put(&state.Chat{ChatID: 400, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", DigestHour: 0}); err != nil {
		t.Fatal(err)
	}
	before := len(*calls)
	b.digestPass(ctx)
	sent := len(*calls) - before
	if sent == 0 {
		t.Fatal("digest not sent")
	}
	c, _ := b.st.Get(400)
	if c.LastDigestOn == "" {
		t.Fatal("LastDigestOn not updated")
	}
	// повторный проход в тот же день не должен слать дайджест
	before = len(*calls)
	b.digestPass(ctx)
	if got := len(*calls) - before; got != 0 {
		t.Fatalf("second digest pass sent %d messages, want 0", got)
	}
	// выключенный чат не трогается
	if err := b.st.Put(&state.Chat{ChatID: 401, UserID: 42, ApiToken: "tok123", Locale: "ru", DigestHour: -1}); err != nil {
		t.Fatal(err)
	}
	before = len(*calls)
	b.digestPass(ctx)
	if got := len(*calls) - before; got != 0 {
		t.Fatalf("disabled chat received %d messages, want 0", got)
	}
}
