// Тесты привязки существующего аккаунта PSP по коду и напоминаний с учётом дневника.
package bot

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pspbot/internal/i18n"
	"pspbot/internal/state"
	"pspbot/internal/tg"
)

// newBotWithPSP — бот с кастомным mock-PSP (для проверки запросов и ответов).
func newBotWithPSP(t *testing.T, h http.Handler) (*Bot, *[]tgCall) {
	t.Helper()
	tgSrv, calls := mockTG(t)
	pspSrv := httptest.NewServer(h)
	t.Cleanup(pspSrv.Close)
	st, err := state.Load(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	tgc := tg.NewClient("TESTTOKEN")
	tgc.SetBaseURL(tgSrv.URL)
	return New(tgc, pspSrv.URL, st, 1), calls
}

// ---- привязка аккаунта по коду ----

func TestLinkSuccessVariants(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		lang       string
		wantLocale string
		wantNote   string
	}{
		{"start with code and spaces/lowercase", "/start   abcd1234  ", "ru", "ru", "общие"},
		{"start with bot mention", "/start@psp_status_bot ABCD1234", "en", "en", "shared"},
		{"link command", "/link abcd1234", "en", "en", "shared"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, calls := newTestBot(t)
			ctx := context.Background()
			// незавершённая регистрация должна быть сброшена после привязки
			b.handle(ctx, upd(700, tc.lang, "/start"))
			if b.sess(700).stage != "name" {
				t.Fatalf("precondition: stage = %q, want name", b.sess(700).stage)
			}
			b.handle(ctx, upd(700, tc.lang, tc.text))
			c, ok := b.st.Get(700)
			if !ok {
				t.Fatal("chat not linked after redeem")
			}
			if c.UserID != 77 || c.ApiToken != "sess-tok" || c.Name != "Petya" {
				t.Fatalf("linked chat = %+v", c)
			}
			if c.Locale != tc.wantLocale {
				t.Fatalf("locale = %q, want %q", c.Locale, tc.wantLocale)
			}
			if c.DigestHour != 8 || c.RateHour != 21 || !c.RemOffered {
				t.Fatalf("defaults = digest %d rate %d remOffered %v, want 8/21/true",
					c.DigestHour, c.RateHour, c.RemOffered)
			}
			if s := b.sess(700); s.stage != "" {
				t.Fatalf("onboarding session not dropped: stage = %q", s.stage)
			}
			html := lastRichHTML(t, calls)
			if !strings.Contains(html, "Petya") || !strings.Contains(html, tc.wantNote) {
				t.Fatalf("success message lacks name/shared note:\n%s", html)
			}
		})
	}
}

func TestLinkAlreadyLinkedDoesNotRedeem(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	putChat(t, b, &state.Chat{
		ChatID: 710, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru",
		DigestHour: 8, RateHour: 21, RemOffered: true,
	})
	for _, text := range []string{"/link ABCD1234", "/start ABCD1234"} {
		b.handle(ctx, upd(710, "ru", text))
		c, _ := b.st.Get(710)
		if c.UserID != 42 || c.ApiToken != "tok123" {
			t.Fatalf("%q replaced linked account: %+v", text, c)
		}
		body := lastSendBody(t, calls)
		if !strings.Contains(body.Text, "/unlink") {
			t.Fatalf("%q reply = %q, want /unlink hint", text, body.Text)
		}
	}
}

func TestLinkInvalidCodeStaysUnlinked(t *testing.T) {
	b, calls := newTestBot(t)
	ctx := context.Background()
	b.handle(ctx, upd(720, "en", "/link WRONG"))
	if _, ok := b.st.Get(720); ok {
		t.Fatal("chat linked with invalid code")
	}
	body := lastSendBody(t, calls)
	if !strings.Contains(body.Text, "invalid or expired") {
		t.Fatalf("invalid code reply = %q", body.Text)
	}

	// /link без кода — подсказка, чат не привязан
	b.handle(ctx, upd(721, "ru", "/link"))
	if _, ok := b.st.Get(721); ok {
		t.Fatal("chat linked without code")
	}
	body = lastSendBody(t, calls)
	if !strings.Contains(body.Text, "/link") {
		t.Fatalf("usage reply = %q", body.Text)
	}
}

// ---- /unlink ----

func TestUnlinkRevokesSession(t *testing.T) {
	var mu sync.Mutex
	var revokeAuth []string
	psp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" && r.URL.Path == "/api/v1/users/77/telegram/unlink" {
			mu.Lock()
			revokeAuth = append(revokeAuth, r.Header.Get("Authorization"))
			mu.Unlock()
			fmt.Fprintf(w, `{"linked":false}`)
			return
		}
		w.WriteHeader(404)
		fmt.Fprintf(w, `{"error":{"code":"not_found","message":"nope"}}`)
	})
	b, calls := newBotWithPSP(t, psp)
	putChat(t, b, &state.Chat{
		ChatID: 730, UserID: 77, ApiToken: "sess-tok", Name: "Petya", Locale: "en",
		DigestHour: 8, RateHour: 21, RemOffered: true,
	})
	b.handle(context.Background(), upd(730, "en", "/unlink"))
	if _, ok := b.st.Get(730); ok {
		t.Fatal("local state not deleted after unlink")
	}
	mu.Lock()
	got := append([]string(nil), revokeAuth...)
	mu.Unlock()
	if len(got) != 1 || got[0] != "Bearer sess-tok" {
		t.Fatalf("revoke calls = %v, want one Bearer sess-tok", got)
	}
	body := lastSendBody(t, calls)
	if !strings.Contains(body.Text, i18n.Get("en").Unlinked) {
		t.Fatalf("unlink reply = %q", body.Text)
	}
}

func TestUnlinkDeletesLocalStateWhenNetworkFails(t *testing.T) {
	b, calls := newTestBot(t)
	// ломаем адрес PSP после создания бота: запрос ревокации не пройдёт
	b.api = "http://127.0.0.1:1"
	putChat(t, b, &state.Chat{
		ChatID: 731, UserID: 77, ApiToken: "sess-tok", Name: "Petya", Locale: "en",
		DigestHour: 8, RateHour: 21, RemOffered: true,
	})
	b.handle(context.Background(), upd(731, "en", "/unlink"))
	if _, ok := b.st.Get(731); ok {
		t.Fatal("local state not deleted when revoke failed")
	}
	body := lastSendBody(t, calls)
	if !strings.Contains(body.Text, i18n.Get("en").Unlinked) {
		t.Fatalf("unlink reply = %q", body.Text)
	}
}

// ---- напоминания с учётом дневника ----

func ratingsPSP(t *testing.T, ratingsJSON string) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v1/users/42/ratings":
			fmt.Fprintf(w, `{"items":%s}`, ratingsJSON)
		case r.Method == "GET" && r.URL.Path == "/api/v1/users/42":
			fmt.Fprintf(w, `{"id":42,"name":"Vasya","latitude":55.75,"longitude":37.62,"timezone":"UTC","locale":"ru"}`)
		default:
			w.WriteHeader(404)
			fmt.Fprintf(w, `{"error":{"code":"not_found","message":"nope"}}`)
		}
	})
}

func TestRatePassSkipsWhenRatedToday(t *testing.T) {
	cases := []struct {
		name    string
		ratings string
	}{
		{
			"rated_for matches today",
			`[{"id":1,"value":80,"rated_at":"2026-12-13T22:00:00Z","rated_on":"2026-12-13","rated_for":"2026-12-14"}]`,
		},
		{
			"fallback to rated_on",
			`[{"id":1,"value":80,"rated_at":"2026-12-14T12:00:00Z","rated_on":"2026-12-14"}]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, calls := newBotWithPSP(t, ratingsPSP(t, tc.ratings))
			b.now = func() time.Time { return time.Date(2026, 12, 14, 22, 5, 0, 0, time.UTC) }
			putChat(t, b, &state.Chat{
				ChatID: 740, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru",
				DigestHour: -1, RateHour: 21, RemOffered: true,
			})
			before := len(*calls)
			b.ratePass(context.Background())
			if got := len(*calls) - before; got != 0 {
				t.Fatalf("ratePass sent %d messages, want 0 (already rated today)", got)
			}
			c, _ := b.st.Get(740)
			if c.LastRateOn != "2026-12-14" {
				t.Fatalf("LastRateOn = %q, want 2026-12-14", c.LastRateOn)
			}
		})
	}
}

func TestRatePassSendsWhenNoRatingToday(t *testing.T) {
	b, calls := newBotWithPSP(t, ratingsPSP(t,
		`[{"id":1,"value":80,"rated_at":"2026-12-13T12:00:00Z","rated_on":"2026-12-13","rated_for":"2026-12-13"}]`))
	b.now = func() time.Time { return time.Date(2026, 12, 14, 22, 5, 0, 0, time.UTC) }
	putChat(t, b, &state.Chat{
		ChatID: 741, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru",
		DigestHour: -1, RateHour: 21, RemOffered: true,
	})
	before := len(*calls)
	b.ratePass(context.Background())
	if got := len(*calls) - before; got != 1 {
		t.Fatalf("ratePass sent %d messages, want 1", got)
	}
	body := lastSendBody(t, calls)
	if !strings.Contains(body.Text, "Добрый вечер") {
		t.Fatalf("rate prompt = %q", body.Text)
	}
	c, _ := b.st.Get(741)
	if c.LastRateOn != "2026-12-14" {
		t.Fatalf("LastRateOn = %q, want 2026-12-14", c.LastRateOn)
	}
}

func TestRatePassRatingsErrorRetriesNextTick(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	psp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v1/users/42/ratings":
			if fail.Load() {
				w.WriteHeader(500)
				fmt.Fprintf(w, `{"error":{"code":"internal","message":"boom"}}`)
				return
			}
			fmt.Fprintf(w, `{"items":[]}`)
		case r.Method == "GET" && r.URL.Path == "/api/v1/users/42":
			fmt.Fprintf(w, `{"id":42,"name":"Vasya","timezone":"UTC","locale":"ru"}`)
		default:
			w.WriteHeader(404)
			fmt.Fprintf(w, `{"error":{"code":"not_found","message":"nope"}}`)
		}
	})
	b, calls := newBotWithPSP(t, psp)
	b.now = func() time.Time { return time.Date(2026, 12, 14, 22, 5, 0, 0, time.UTC) }
	putChat(t, b, &state.Chat{
		ChatID: 742, UserID: 42, ApiToken: "tok123", Name: "Vasya", Locale: "ru",
		DigestHour: -1, RateHour: 21, RemOffered: true,
	})
	before := len(*calls)
	b.ratePass(context.Background())
	if got := len(*calls) - before; got != 0 {
		t.Fatalf("ratePass sent %d messages on ratings error, want 0", got)
	}
	c, _ := b.st.Get(742)
	if c.LastRateOn != "" {
		t.Fatalf("LastRateOn = %q on ratings error, want empty", c.LastRateOn)
	}

	fail.Store(false)
	b.ratePass(context.Background())
	if got := len(*calls) - before; got != 1 {
		t.Fatalf("retry ratePass sent %d messages, want 1", got)
	}
	c, _ = b.st.Get(742)
	if c.LastRateOn != "2026-12-14" {
		t.Fatalf("LastRateOn = %q after retry, want 2026-12-14", c.LastRateOn)
	}
}

func TestDigestAuthRequiredSkipsGracefully(t *testing.T) {
	psp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(401)
		fmt.Fprintf(w, `{"error":{"code":"auth_required","message":"session revoked"}}`)
	})
	b, calls := newBotWithPSP(t, psp)
	b.now = func() time.Time { return time.Date(2026, 12, 14, 8, 5, 0, 0, time.UTC) }
	putChat(t, b, &state.Chat{
		ChatID: 750, UserID: 42, ApiToken: "revoked", Name: "Vasya", Locale: "ru",
		DigestHour: 8, RateHour: 21, RemOffered: true,
	})
	before := len(*calls)
	b.digestPass(context.Background())
	b.digestPass(context.Background())
	b.ratePass(context.Background())
	if got := len(*calls) - before; got != 0 {
		t.Fatalf("scheduler sent %d messages for revoked session, want 0", got)
	}
	c, _ := b.st.Get(750)
	if c.LastDigestOn != "" || c.LastRateOn != "" {
		t.Fatalf("revoked chat marked sent: %+v", c)
	}
}
