// Тесты retry-политики напоминаний: провал отправки не съедает день.
package bot

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"pspbot/internal/state"
	"pspbot/internal/tg"
)

// failTG — Telegram, отклоняющий любую отправку (как заблокированный бот
// или недоступный API).
func failTG(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(400)
		fmt.Fprintf(w, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestReminderRetryOnSendFailure — если Telegram отверг отправку, день НЕ
// помечается отправленным: напоминание повторится на следующем тике, а не
// потеряется молча на сутки. После успеха — помечается и не дублируется.
func TestReminderRetryOnSendFailure(t *testing.T) {
	ctx := context.Background()
	failSrv := failTG(t)
	pspSrv := mockPSP(t)
	st, err := state.Load(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	tgc := tg.NewClient("TESTTOKEN")
	tgc.SetBaseURL(failSrv.URL)
	b := New(tgc, pspSrv.URL, st, 1)
	// фиксируем время: 21:30 UTC — час позже и DigestHour, и RateHour
	b.now = func() time.Time { return time.Date(2026, 12, 14, 21, 30, 0, 0, time.UTC) }

	putChat(t, b, &state.Chat{ChatID: 600, UserID: 42, ApiToken: "tok123",
		Name: "Vasya", Locale: "ru", DigestHour: 21, RateHour: 21})

	// 1. Telegram недоступен: оба пасса пытаются, но день не помечают
	b.digestPass(ctx)
	b.ratePass(ctx)
	c, _ := b.st.Get(600)
	if c.LastDigestOn != "" {
		t.Fatalf("LastDigestOn помечен при провале отправки: %q", c.LastDigestOn)
	}
	if c.LastRateOn != "" {
		t.Fatalf("LastRateOn помечен при провале отправки: %q", c.LastRateOn)
	}

	// 2. Telegram ожил (failover без рестарта): тот же тик доставляет оба
	okSrv, calls := mockTG(t)
	tgc.SetBaseURL(okSrv.URL)
	b.digestPass(ctx)
	b.ratePass(ctx)
	c, _ = b.st.Get(600)
	if c.LastDigestOn != "2026-12-14" {
		t.Fatalf("LastDigestOn не помечен после успешной отправки: %q", c.LastDigestOn)
	}
	if c.LastRateOn != "2026-12-14" {
		t.Fatalf("LastRateOn не помечен после успешной отправки: %q", c.LastRateOn)
	}
	if got := len(*calls); got < 2 {
		t.Fatalf("ожидалось ≥2 отправок (digest+rate), получено %d", got)
	}

	// 3. Повторные проходы в тот же день не дублируют сообщения
	before := len(*calls)
	b.digestPass(ctx)
	b.ratePass(ctx)
	if got := len(*calls) - before; got != 0 {
		t.Fatalf("второй проход отправил %d сообщений, want 0", got)
	}
}
