// Тесты диалоговой логики против mock-серверов Telegram и PSP.
package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pspbot/internal/i18n"
	"pspbot/internal/state"
	"pspbot/internal/tg"
)

// tgCall — записанный вызов метода Telegram (путь + тело запроса).
type tgCall struct{ Path, Body string }

// mockTG — сервер, который отвечает ok на любые методы Telegram
// и записывает все вызовы с телами запросов.
func mockTG(t *testing.T) (*httptest.Server, *[]tgCall) {
	calls := &[]tgCall{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*calls = append(*calls, tgCall{Path: r.URL.Path, Body: string(body)})
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"ok":true,"result":[]}`)
	}))
	t.Cleanup(srv.Close)
	return srv, calls
}

// mockPSP — сервер PSP-API: создаёт юзера, отвечает на conditions/ratings.
func mockPSP(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/v1/users":
			fmt.Fprintf(w, `{"id":42,"name":"Vasya","latitude":55.75,"longitude":37.62,"timezone":"Europe/Moscow","locale":"ru","api_token":"tok123"}`)
		case r.Method == "POST" && r.URL.Path == "/api/v1/telegram/redeem":
			var body struct {
				Code string `json:"code"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Code == "ABCD1234" {
				fmt.Fprintf(w, `{"user":{"id":77,"name":"Petya","latitude":55.75,"longitude":37.62,"timezone":"Europe/Moscow","locale":"ru"},"api_token":"sess-tok"}`)
			} else {
				w.WriteHeader(400)
				fmt.Fprintf(w, `{"error":{"code":"telegram_code_invalid","message":"invalid or expired code"}}`)
			}
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/telegram/unlink"):
			fmt.Fprintf(w, `{"linked":false}`)
		case r.Method == "GET" && strings.Contains(r.URL.Path, "/ratings"):
			fmt.Fprintf(w, `{"items":[
				{"id":2,"user_id":42,"value":80,"rated_at":"2026-12-07T12:00:00Z","rated_on":"2026-12-07","rated_for":"2026-12-07"},
				{"id":1,"user_id":42,"value":60,"rated_at":"2026-12-06T12:00:00Z","rated_on":"2026-12-06"}]}`)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/v1/users/"):
			fmt.Fprintf(w, `{"id":42,"name":"Vasya","latitude":55.75,"longitude":37.62,"timezone":"UTC","locale":"ru"}`)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/v1/conditions"):
			fmt.Fprintf(w, `{"location":{"latitude":55.75,"longitude":37.62,"timezone":"Europe/Moscow"},
				"weather":{"temperature_c":-1.3,"humidity_pct":90,"pressure_msl_hpa":1016.1,"pressure_trend_3h_hpa":-2.1,"wind_speed_kmh":6.4,"uv_index":0.5},
				"air_quality":{"european_aqi":56,"pm2_5":17.4},
				"astro":{"moon_phase":"new","moon_illumination":0.003,"sun_sign":"Sagittarius","retro_count":3},
				"day_index":{"score":83.2,"factors":[{"name":"pressure_trend","delta":-4.4},{"name":"air_quality","delta":-9.8}]},
				"personal":{"sun_sign":"Leo","sun_longitude":253.4,
					"aspects":[{"type":"trine","a":"Moon","b":"natal Sun","orb":2.1}],
					"moon_harmony":"harmonious","delta":-3.0,"personal_day_index":79.7}}`)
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

func newTestBot(t *testing.T) (*Bot, *[]tgCall) {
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

// ---- вспомогательные конструкторы апдейтов ----

func upd(chatID int64, lang, text string) tg.Update {
	return tg.Update{Message: &tg.Message{
		Chat: &tg.Chat{ID: chatID}, From: &tg.User{LanguageCode: lang}, Text: text}}
}

func cbupd(chatID int64, lang, data string) tg.Update {
	return tg.Update{Callback: &tg.CallbackQ{
		ID: "cb", From: &tg.User{LanguageCode: lang},
		Message: &tg.Message{Chat: &tg.Chat{ID: chatID}}, Data: data}}
}

// tgReqBody — разобранное тело запроса к Telegram.
type tgReqBody struct {
	Text        string `json:"text"`
	RichMessage *struct {
		HTML string `json:"html"`
	} `json:"rich_message"`
	ReplyMarkup *tg.ReplyMarkup `json:"reply_markup"`
}

func lastCall(t *testing.T, calls *[]tgCall) tgCall {
	if len(*calls) == 0 {
		t.Fatal("no tg calls recorded")
	}
	return (*calls)[len(*calls)-1]
}

// lastSendBody — последний sendMessage (обычный текст + разметка).
func lastSendBody(t *testing.T, calls *[]tgCall) tgReqBody {
	for i := len(*calls) - 1; i >= 0; i-- {
		if c := (*calls)[i]; strings.Contains(c.Path, "sendMessage") {
			var body tgReqBody
			if err := json.Unmarshal([]byte(c.Body), &body); err != nil {
				t.Fatalf("unmarshal sendMessage body: %v", err)
			}
			return body
		}
	}
	t.Fatal("no sendMessage call recorded")
	return tgReqBody{}
}

// lastRichHTML — HTML последнего sendRichMessage.
func lastRichHTML(t *testing.T, calls *[]tgCall) string {
	for i := len(*calls) - 1; i >= 0; i-- {
		if c := (*calls)[i]; strings.Contains(c.Path, "sendRichMessage") {
			var body tgReqBody
			if err := json.Unmarshal([]byte(c.Body), &body); err != nil {
				t.Fatalf("unmarshal sendRichMessage body: %v", err)
			}
			if body.RichMessage == nil {
				t.Fatal("sendRichMessage without rich_message")
			}
			return body.RichMessage.HTML
		}
	}
	t.Fatal("no sendRichMessage call recorded")
	return ""
}

// putChat — быстрое создание зарегистрированного чата в сторе.
func putChat(t *testing.T, b *Bot, c *state.Chat) {
	t.Helper()
	if err := b.st.Put(c); err != nil {
		t.Fatal(err)
	}
}

// ---- существующие сценарии ----

func TestStartAsksName(t *testing.T) {
	b, calls := newTestBot(t)
	b.handle(context.Background(), upd(100, "ru", "/start"))
	last := lastCall(t, calls)
	if !strings.Contains(last.Path, "sendMessage") && !strings.Contains(last.Path, "sendRichMessage") {
		t.Fatalf("expected sendMessage or sendRichMessage, got %v", last.Path)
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
	b.handle(ctx, upd(200, "en", "/start"))
	// имя
	b.handle(ctx, upd(200, "en", "Vasya"))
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
	b.handle(ctx, upd(200, "en", "/skip"))
	if s := b.sess(200); s.stage != "" {
		t.Fatalf("stage after skip = %q, want empty", s.stage)
	}
}

func TestRateCommand(t *testing.T) {
	b, _ := newTestBot(t)
	ctx := context.Background()
	putChat(t, b, &state.Chat{ChatID: 300, UserID: 42, ApiToken: "tok123", Locale: "ru", DigestHour: -1})
	b.handle(ctx, upd(300, "ru", "/rate 75"))
	// без ошибок = ок; мок отвечает rated_on, postRate шлёт rich-подтверждение
}

func TestRateCallback(t *testing.T) {
	b, _ := newTestBot(t)
	ctx := context.Background()
	putChat(t, b, &state.Chat{ChatID: 301, UserID: 42, ApiToken: "tok123", Locale: "ru", DigestHour: -1})
	b.handle(ctx, cbupd(301, "ru", "rate:70"))
}

func TestUnlinkedGuard(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	b.handle(ctx, upd(999, "ru", "/conditions"))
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
	putChat(t, b, &state.Chat{ChatID: 400, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", DigestHour: 0})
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
	if !c.SeenIntro {
		t.Fatal("SeenIntro not set after first digest")
	}
	// повторный проход в тот же день не должен слать дайджест
	before = len(*calls)
	b.digestPass(ctx)
	if got := len(*calls) - before; got != 0 {
		t.Fatalf("second digest pass sent %d messages, want 0", got)
	}
	// выключенный чат не трогается
	putChat(t, b, &state.Chat{ChatID: 401, UserID: 42, ApiToken: "tok123", Locale: "ru", DigestHour: -1})
	before = len(*calls)
	b.digestPass(ctx)
	if got := len(*calls) - before; got != 0 {
		t.Fatalf("disabled chat received %d messages, want 0", got)
	}
}

// ---- новые сценарии (фичи 1–3) ----

// (1) Регресс двойного экранирования: rich-ответы postRate/onConditions/
// digestPass должны содержать живой <i>, а не &lt;i&gt;.
func TestRichNoDoubleEscape(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	putChat(t, b, &state.Chat{ChatID: 510, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", DigestHour: -1})

	check := func(where string) {
		t.Helper()
		html := lastRichHTML(t, calls)
		if !strings.Contains(html, "<i>") {
			t.Fatalf("%s: rich HTML lacks live <i> tag:\n%s", where, html)
		}
		if strings.Contains(html, "&lt;i&gt;") {
			t.Fatalf("%s: rich HTML contains double-escaped &lt;i&gt;:\n%s", where, html)
		}
	}

	b.handle(ctx, upd(510, "ru", "/rate 75"))
	check("postRate")

	b.handle(ctx, upd(510, "ru", "/conditions"))
	check("onConditions")

	if err := b.st.Update(510, func(ch *state.Chat) { ch.DigestHour = 0 }); err != nil {
		t.Fatal(err)
	}
	b.digestPass(ctx)
	check("digestPass")
}

// (2) Регистрация завершается ПОСТОЯННОЙ клавиатурой (resize, без one_time).
func TestRegistrationEndsWithPersistentMenu(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	b.handle(ctx, upd(520, "en", "/start"))
	b.handle(ctx, upd(520, "en", "Vasya"))
	b.handle(ctx, tg.Update{Message: &tg.Message{
		Chat: &tg.Chat{ID: 520}, From: &tg.User{LanguageCode: "en"},
		Location: &tg.Location{Latitude: 55.75, Longitude: 37.62}}})
	b.handle(ctx, upd(520, "en", "/skip"))

	last := lastCall(t, calls)
	if !strings.Contains(last.Path, "sendRichMessage") {
		t.Fatalf("last call = %s, want sendRichMessage", last.Path)
	}
	var body tgReqBody
	if err := json.Unmarshal([]byte(last.Body), &body); err != nil {
		t.Fatal(err)
	}
	rm := body.ReplyMarkup
	if rm == nil || rm.Remove {
		t.Fatalf("reply_markup = %+v, want persistent keyboard", rm)
	}
	if !rm.Resize {
		t.Fatal("persistent menu must have resize=true")
	}
	if rm.OneTime {
		t.Fatal("persistent menu must NOT have one_time=true")
	}
	if len(rm.Keyboard) != 2 || len(rm.Keyboard[0]) != 3 || len(rm.Keyboard[1]) != 3 {
		t.Fatalf("keyboard layout = %+v, want 2 rows of 3", rm.Keyboard)
	}
	T := i18n.Get("en")
	if rm.Keyboard[0][0].Text != T.BtnNow || rm.Keyboard[1][2].Text != T.BtnMore {
		t.Fatalf("menu labels = %+v", rm.Keyboard)
	}
}

// (3) «☰ Ещё» подменяет клавиатуру, «⬅️ Назад» возвращает главную.
func TestMenuMoreAndBack(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	T := i18n.Get("ru")
	putChat(t, b, &state.Chat{ChatID: 530, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", DigestHour: -1})

	b.handle(ctx, upd(530, "ru", T.BtnMore))
	body := lastSendBody(t, calls)
	if !strings.Contains(body.Text, T.MorePanel) {
		t.Fatalf("more panel text = %q", body.Text)
	}
	if got := body.ReplyMarkup.Keyboard[0][2].Text; got != T.BtnSettings {
		t.Fatalf("more panel first row = %+v, want settings at third place", body.ReplyMarkup.Keyboard[0])
	}

	b.handle(ctx, upd(530, "ru", T.BtnBack))
	body = lastSendBody(t, calls)
	if got := body.ReplyMarkup.Keyboard[0][0].Text; got != T.BtnNow {
		t.Fatalf("back panel first button = %q, want %q", got, T.BtnNow)
	}
	if body.ReplyMarkup.OneTime {
		t.Fatal("back to main menu must not be one_time")
	}
}

// (4) Настройки: setmd → md:8 → DigestHour==8 и подтверждение.
func TestSettingsSetDigestHour(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	T := i18n.Get("ru")
	putChat(t, b, &state.Chat{ChatID: 540, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", DigestHour: -1, RateHour: -1})

	b.handle(ctx, upd(540, "ru", T.BtnSettings))
	body := lastSendBody(t, calls)
	if !strings.Contains(body.Text, "Часовой пояс") {
		t.Fatalf("settings text = %q", body.Text)
	}
	var sawSetmd bool
	for _, row := range body.ReplyMarkup.Inline {
		for _, btn := range row {
			if btn.Data == "setmd" {
				sawSetmd = true
			}
		}
	}
	if !sawSetmd {
		t.Fatalf("settings keyboard lacks setmd: %+v", body.ReplyMarkup.Inline)
	}

	b.handle(ctx, cbupd(540, "ru", "setmd"))
	if last := lastCall(t, calls); !strings.Contains(last.Body, "md:8") {
		t.Fatalf("digest picker body = %s", last.Body)
	}

	b.handle(ctx, cbupd(540, "ru", "md:8"))
	c, _ := b.st.Get(540)
	if c.DigestHour != 8 {
		t.Fatalf("DigestHour = %d, want 8", c.DigestHour)
	}
	body = lastSendBody(t, calls)
	if !strings.Contains(body.Text, "Готово") || !strings.Contains(body.Text, "08:00") {
		t.Fatalf("confirmation text = %q", body.Text)
	}
}

// (5) ratePass: час прошёл → вечерний вопрос с кнопками qrate; повтор — тишина.
func TestRatePassEvening(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	b.now = func() time.Time { return time.Date(2026, 12, 8, 19, 5, 0, 0, time.UTC) }
	putChat(t, b, &state.Chat{ChatID: 550, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", RateHour: 18})
	putChat(t, b, &state.Chat{ChatID: 551, UserID: 42, ApiToken: "tok123", Name: "Idler", Locale: "ru", RateHour: 0}) // 0 = выкл

	before := len(*calls)
	b.ratePass(ctx)
	if got := len(*calls) - before; got != 1 {
		t.Fatalf("ratePass sent %d messages, want 1", got)
	}
	body := lastSendBody(t, calls)
	if !strings.Contains(body.Text, "Добрый вечер") {
		t.Fatalf("rate prompt text = %q", body.Text)
	}
	var sawQrate75 bool
	for _, row := range body.ReplyMarkup.Inline {
		for _, btn := range row {
			if btn.Data == "qrate:75" {
				sawQrate75 = true
			}
		}
	}
	if !sawQrate75 {
		t.Fatalf("rate prompt keyboard lacks qrate:75: %+v", body.ReplyMarkup.Inline)
	}
	c, _ := b.st.Get(550)
	if c.LastRateOn != "2026-12-08" {
		t.Fatalf("LastRateOn = %q, want 2026-12-08", c.LastRateOn)
	}

	// повтор в тот же день — не отправляется
	before = len(*calls)
	b.ratePass(ctx)
	if got := len(*calls) - before; got != 0 {
		t.Fatalf("second ratePass sent %d messages, want 0", got)
	}
}

// (6) qrate:75 → PostRating + follow-up про прогулку.
func TestQrateCallback(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	putChat(t, b, &state.Chat{ChatID: 560, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", DigestHour: -1})
	b.handle(ctx, cbupd(560, "ru", "qrate:75"))
	body := lastSendBody(t, calls)
	if !strings.Contains(body.Text, "прогулка") || !strings.Contains(body.Text, "75") {
		t.Fatalf("qrate:75 follow-up = %q", body.Text)
	}
}

// (7) Незнакомый юзер жмёт кнопку меню → вежливое «Мы ещё не знакомы».
func TestMenuUnregistered(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	b.handle(ctx, upd(570, "ru", i18n.Get("ru").BtnNow))
	body := lastSendBody(t, calls)
	if !strings.Contains(body.Text, "Мы ещё не знакомы") {
		t.Fatalf("unregistered menu answer = %q", body.Text)
	}
}

// История: последние 10 оценок списком.
func TestHistoryMenu(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	putChat(t, b, &state.Chat{ChatID: 580, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", DigestHour: -1})
	b.handle(ctx, upd(580, "ru", i18n.Get("ru").BtnHistory))
	html := lastRichHTML(t, calls)
	if !strings.Contains(html, "2026-12-07: 80") || !strings.Contains(html, "2026-12-06: 60") {
		t.Fatalf("history HTML = %q", html)
	}
}

// ---- напоминания: дефолты, легаси-оффер, устойчивость планировщика ----

// (8) Регистрация: напоминания включены по умолчанию (8/21) и упомянуты
// в тексте завершения регистрации; повторный оффер не нужен.
func TestRegistrationDefaultReminders(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	b.handle(ctx, upd(600, "ru", "/start"))
	b.handle(ctx, upd(600, "ru", "Vasya"))
	b.handle(ctx, tg.Update{Message: &tg.Message{
		Chat: &tg.Chat{ID: 600}, From: &tg.User{LanguageCode: "ru"},
		Location: &tg.Location{Latitude: 55.75, Longitude: 37.62}}})
	c, ok := b.st.Get(600)
	if !ok {
		t.Fatal("chat not linked")
	}
	if c.DigestHour != 8 || c.RateHour != 21 {
		t.Fatalf("reminder defaults = digest %d rate %d, want 8/21", c.DigestHour, c.RateHour)
	}
	if !c.RemOffered {
		t.Fatal("new registration must not need the legacy offer")
	}
	html := lastRichHTML(t, calls)
	if !strings.Contains(html, "8:00") || !strings.Contains(html, "21:00") {
		t.Fatalf("registration completion lacks reminder defaults:\n%s", html)
	}
}

// (9) Легаси-чат с -1/-1 получает rem-оффер ровно один раз;
// rem:on включает 8/21 с подтверждением.
func TestLegacyRemOfferOnceAndOn(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	T := i18n.Get("ru")
	putChat(t, b, &state.Chat{ChatID: 610, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", DigestHour: -1, RateHour: -1})

	countOffers := func() int {
		n := 0
		for _, c := range *calls {
			if strings.Contains(c.Body, "rem:on") {
				n++
			}
		}
		return n
	}

	b.handle(ctx, upd(610, "ru", T.BtnNow))
	if n := countOffers(); n != 1 {
		t.Fatalf("offers after first message = %d, want 1", n)
	}
	c, _ := b.st.Get(610)
	if !c.RemOffered {
		t.Fatal("RemOffered not set at offer time")
	}
	// оффер не повторяется на следующих сообщениях
	b.handle(ctx, upd(610, "ru", T.BtnNow))
	if n := countOffers(); n != 1 {
		t.Fatalf("offers after second message = %d, want 1 (no repeats)", n)
	}

	// rem:on → 8/21 + подтверждение
	b.handle(ctx, cbupd(610, "ru", "rem:on"))
	c, _ = b.st.Get(610)
	if c.DigestHour != 8 || c.RateHour != 21 {
		t.Fatalf("after rem:on = digest %d rate %d, want 8/21", c.DigestHour, c.RateHour)
	}
	if !c.RemOffered {
		t.Fatal("after rem:on = RemOffered false")
	}
	body := lastSendBody(t, calls)
	if !strings.Contains(body.Text, "Готово") || !strings.Contains(body.Text, "21:00") {
		t.Fatalf("rem:on confirmation = %q", body.Text)
	}
}

// (10) «Не надо» (rem:off): RemOffered=true, часы не тронуты,
// повторного оффера нет.
func TestLegacyRemOff(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	T := i18n.Get("ru")
	putChat(t, b, &state.Chat{ChatID: 620, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", DigestHour: -1, RateHour: -1})

	b.handle(ctx, upd(620, "ru", T.BtnNow))
	b.handle(ctx, cbupd(620, "ru", "rem:off"))
	c, _ := b.st.Get(620)
	if !c.RemOffered {
		t.Fatal("rem:off must set RemOffered")
	}
	if c.DigestHour != -1 || c.RateHour != -1 {
		t.Fatalf("rem:off changed hours: %+v", c)
	}

	before := len(*calls)
	b.handle(ctx, upd(620, "ru", T.BtnNow))
	for _, call := range (*calls)[before:] {
		if strings.Contains(call.Body, "rem:on") {
			t.Fatalf("repeat offer after rem:off: %s", call.Body)
		}
	}
}

// (11) ratePass: RateHour=21, местное 22:05 → вечерний вопрос + LastRateOn.
func TestRatePassDefaultHour(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	b.now = func() time.Time { return time.Date(2026, 12, 14, 22, 5, 0, 0, time.UTC) }
	putChat(t, b, &state.Chat{ChatID: 630, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", DigestHour: -1, RateHour: 21})

	before := len(*calls)
	b.ratePass(ctx)
	if got := len(*calls) - before; got != 1 {
		t.Fatalf("ratePass sent %d messages, want 1", got)
	}
	c, _ := b.st.Get(630)
	if c.LastRateOn != "2026-12-14" {
		t.Fatalf("LastRateOn = %q, want 2026-12-14", c.LastRateOn)
	}
}

// (12) Паника в проходе планировщика гасится safePass и не валит цикл.
func TestSafePassRecoversPanic(t *testing.T) {
	b, _ := newTestBot(t)
	b.safePass(context.Background(), "panicky", func(context.Context) { panic("boom") })
	ran := false
	b.safePass(context.Background(), "ok", func(context.Context) { ran = true })
	if !ran {
		t.Fatal("pass after panic not invoked — scheduler would be dead")
	}
	// реальные проходы переживают обёртку
	putChat(t, b, &state.Chat{ChatID: 640, UserID: 42, ApiToken: "tok123", Name: "V", Locale: "ru", DigestHour: -1, RateHour: -1, RemOffered: true})
	b.safePass(context.Background(), "digestPass", b.digestPass)
	b.safePass(context.Background(), "ratePass", b.ratePass)
}

// (13) «⚙️ Настройки» заканчиваются подсказкой про местное время.
func TestSettingsLocalTimeHint(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	T := i18n.Get("ru")
	putChat(t, b, &state.Chat{ChatID: 650, UserID: 42, ApiToken: "tok123", Locale: "ru", DigestHour: 8, RateHour: 21, RemOffered: true})
	b.handle(ctx, upd(650, "ru", T.BtnSettings))
	body := lastSendBody(t, calls)
	if !strings.HasSuffix(strings.TrimSpace(body.Text), T.SettingsTZHint) {
		t.Fatalf("settings text must end with local-time hint: %q", body.Text)
	}
}

// (14) Битая таймзона (как alpine-контейнер без tzdata): сообщения не
// уходят, паники нет; после починки зоны — уходят.
func TestSchedulerBrokenTimezone(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	b.now = func() time.Time { return time.Date(2026, 12, 14, 22, 5, 0, 0, time.UTC) }
	b.loadTZ = func(string) (*time.Location, error) { return nil, fmt.Errorf("unknown time zone") }
	putChat(t, b, &state.Chat{ChatID: 660, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru", DigestHour: 8, RateHour: 21, RemOffered: true})

	before := len(*calls)
	b.digestPass(ctx) // не паникует и не шлёт
	b.ratePass(ctx)
	b.ratePass(ctx) // второй тик: тот же молчаливый пропуск без паники
	if got := len(*calls) - before; got != 0 {
		t.Fatalf("scheduler sent %d messages with broken timezone, want 0", got)
	}

	// зона починена (как после встраивания time/tzdata) — сообщение уходит
	b.loadTZ = time.LoadLocation
	b.ratePass(ctx)
	if got := len(*calls) - before; got != 1 {
		t.Fatalf("after tz fix ratePass sent %d messages, want 1", got)
	}
}
