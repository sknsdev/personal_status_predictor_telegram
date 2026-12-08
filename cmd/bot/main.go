package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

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
