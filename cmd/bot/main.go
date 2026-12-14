package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	// tzdata встраивает базу таймзон IANA прямо в бинарник (~800КБ):
	// в alpine-контейнере нет /usr/share/zoneinfo, и без этого
	// time.LoadLocation("Europe/Moscow") ошибся бы, а напоминания
	// молча не уходили бы каждый тик.
	_ "time/tzdata"

	"pspbot/internal/bot"
	"pspbot/internal/state"
	"pspbot/internal/tg"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	token := os.Getenv("PSP_BOT_TOKEN")
	if token == "" {
		log.Fatal("PSP_BOT_TOKEN is required (create a bot via @BotFather)")
	}
	apiURL := env("PSP_API_URL", "http://localhost:8080")
	statePath := env("PSP_STATE_PATH", "telegram_state.json")
	pollSec, err := strconv.Atoi(env("PSP_POLL_TIMEOUT", "30"))
	if err != nil || pollSec < 1 || pollSec > 60 {
		pollSec = 30
	}

	st, err := state.Load(statePath)
	if err != nil {
		log.Fatalf("state load: %v", err)
	}
	log.Printf("psp telegram bot: api=%s state=%s chats=%d", apiURL, statePath, len(st.All()))

	tgc := tg.NewClient(token)

	// fail-fast: проверяем токен до входа в polling-цикл
	meCtx, meCancel := context.WithTimeout(context.Background(), 15*time.Second)
	me, err := tgc.GetMe(meCtx)
	meCancel()
	if err != nil {
		log.Fatalf("token check failed (PSP_BOT_TOKEN неверен?): %v", err)
	}
	log.Printf("authorized as @%s (id %d)", me.Username, me.ID)

	b := bot.New(tgc, apiURL, st, pollSec)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go b.RunDigest(ctx)

	done := make(chan error, 1)
	go func() { done <- b.Run(ctx) }()

	select {
	case <-ctx.Done():
		log.Println("shutdown")
	case err := <-done:
		if err != nil && err != context.Canceled {
			log.Fatalf("poll loop: %v", err)
		}
	}
	// даём фоновым отправкам секунду на завершение
	time.Sleep(time.Second)
}
