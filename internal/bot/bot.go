// Package bot — диалоговая логика: регистрация, команды, дайджест.
package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"pspbot/internal/api"
	"pspbot/internal/i18n"
	"pspbot/internal/state"
	"pspbot/internal/tg"
)

type Bot struct {
	tg   *tg.Client
	api  string // базовый URL PSP-бэкенда
	st   *state.Store
	poll int

	mu       sync.Mutex
	sessions map[int64]*session // только in-memory диалоги регистрации
}

type session struct {
	stage  string // "name" | "location" | "birth"
	name   string
	locale string
}

func New(tgc *tg.Client, apiBase string, st *state.Store, pollSec int) *Bot {
	return &Bot{
		tg: tgc, api: apiBase, st: st, poll: pollSec,
		sessions: map[int64]*session{},
	}
}

func (b *Bot) sess(chatID int64) *session {
	b.mu.Lock()
	defer b.mu.Unlock()
	s, ok := b.sessions[chatID]
	if !ok {
		s = &session{}
		b.sessions[chatID] = s
	}
	return s
}

func (b *Bot) dropSess(chatID int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.sessions, chatID)
}

// Run — главный цикл long polling. Блокирует до отмены ctx.
func (b *Bot) Run(ctx context.Context) error {
	var offset int64
	for {
		ups, err := b.tg.GetUpdates(ctx, offset, b.poll)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			time.Sleep(3 * time.Second)
			continue
		}
		for _, u := range ups {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			b.handle(ctx, u)
		}
	}
}

func (b *Bot) handle(ctx context.Context, u tg.Update) {
	if u.Callback != nil {
		b.onCallback(ctx, u.Callback)
		return
	}
	m := u.Message
	if m == nil || m.Chat == nil {
		return
	}
	chatID := m.Chat.ID
	lang := "en"
	if m.From != nil && m.From.LanguageCode != "" {
		lang = m.From.LanguageCode
	}
	T := i18n.Get(lang)

	// геопозиция — прежде команд (может быть шагом регистрации)
	if m.Location != nil {
		b.onLocation(ctx, chatID, lang, m.Location)
		return
	}

	text := strings.TrimSpace(m.Text)
	switch {
	case text == "/start" || text == "/start@psp_status_bot":
		b.onStart(ctx, chatID, lang, T)
	case strings.HasPrefix(text, "/rate"):
		b.onRate(ctx, chatID, lang, T, text)
	case text == "/conditions":
		b.onConditions(ctx, chatID, lang, T)
	case text == "/forecast":
		b.onForecast(ctx, chatID, lang, T)
	case text == "/horoscope":
		b.onHoroscope(ctx, chatID, lang, T)
	case text == "/profile":
		b.onProfile(ctx, chatID, lang, T)
	case text == "/export":
		b.onExport(ctx, chatID, lang, T)
	case strings.HasPrefix(text, "/setbirthdate"):
		b.onSetBirth(ctx, chatID, lang, T, text)
	case strings.HasPrefix(text, "/digest"):
		b.onDigest(ctx, chatID, lang, T, text)
	case text == "/unlink":
		b.onUnlink(ctx, chatID, lang, T)
	case text == "/help":
		b.send(chatID, T.HelpHeader+"\n"+T.HelpBody, tg.RemoveKB())
	default:
		// свободный текст: шаг регистрации или подсказка
		s := b.sess(chatID)
		b.mu.Lock()
		stage := s.stage
		b.mu.Unlock()
		if stage == "name" {
			s.name = text
			b.mu.Lock()
			s.stage = "location"
			b.mu.Unlock()
			b.send(chatID, fmt.Sprintf(T.AskLocation, text), tg.ReplyKB([]tg.ReplyButton{{Text: locBtn(lang), Location: true}}))
			return
		}
		if stage == "birth" {
			if text == "/skip" {
				b.dropSess(chatID)
				b.send(chatID, T.HelpHeader+"\n"+T.HelpBody, tg.RemoveKB())
				return
			}
			b.saveBirth(ctx, chatID, lang, T, text)
			return
		}
		b.send(chatID, T.NotLinked+"\n"+T.HelpHeader+"\n"+T.HelpBody, nil)
	}
}

func locBtn(lang string) string {
	if i18n.Norm(lang) == "ru" {
		return "📍 Отправить геопозицию"
	}
	return "📍 Send location"
}

func skipBtn(lang string) string {
	if i18n.Norm(lang) == "ru" {
		return "Пропустить"
	}
	return "Skip"
}

func (b *Bot) send(chatID int64, text string, markup *tg.ReplyMarkup) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = b.tg.SendMessage(ctx, chatID, text, markup)
}

func (b *Bot) client(tok string) *api.Client { return api.NewClient(b.api, tok) }

// ---- /start ----

func (b *Bot) onStart(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	if c, ok := b.st.Get(chatID); ok {
		b.send(chatID, fmt.Sprintf(T.WelcomeLinked, c.Name), tg.RemoveKB())
		return
	}
	s := b.sess(chatID)
	b.mu.Lock()
	s.stage = "name"
	s.locale = i18n.Norm(lang)
	b.mu.Unlock()
	b.send(chatID, T.WelcomeNew+"\n\n"+T.AskName, tg.RemoveKB())
}

// ---- геопозиция ----

func (b *Bot) onLocation(ctx context.Context, chatID int64, lang string, loc *tg.Location) {
	s := b.sess(chatID)
	b.mu.Lock()
	stage := s.stage
	name := s.name
	b.mu.Unlock()
	if stage != "location" {
		// геопозиция вне регистрации — можно показать условия по точке
		b.send(chatID, "lat/lon: "+fmt.Sprintf("%.4f, %.4f", loc.Latitude, loc.Longitude), nil)
		return
	}
	T := i18n.Get(lang)
	if name == "" {
		name = "Telegram user"
	}
	c := b.client("")
	u, tok, err := c.CreateUser(ctx, name, loc.Latitude, loc.Longitude, i18n.Norm(lang), "")
	if err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	chat := &state.Chat{
		ChatID: chatID, UserID: u.ID, ApiToken: tok, Name: u.Name,
		Locale: i18n.Norm(lang), DigestHour: -1,
	}
	if err := b.st.Put(chat); err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	b.dropSess(chatID)
	b.send(chatID, fmt.Sprintf(T.Linked, u.ID, u.Timezone, tok), nil)
	// мягкий шаг: дата рождения
	s2 := b.sess(chatID)
	b.mu.Lock()
	s2.stage = "birth"
	s2.name = name
	b.mu.Unlock()
	b.send(chatID, T.AskBirthDate, tg.ReplyKB([]tg.ReplyButton{{Text: skipBtn(lang)}}))
}

// ---- /rate ----

func rateRow(lang string) []tg.InlineButton {
	var row []tg.InlineButton
	for _, v := range []int{10, 30, 50, 70, 90} {
		row = append(row, tg.InlineButton{Text: fmt.Sprintf("%d", v), Data: fmt.Sprintf("rate:%d", v)})
	}
	return row
}

func (b *Bot) onRate(ctx context.Context, chatID int64, lang string, T i18n.Msgs, text string) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	parts := strings.Fields(text)
	if len(parts) == 2 {
		v, err := strconv.Atoi(parts[1])
		if err != nil || v < 0 || v > 100 {
			b.send(chatID, T.RateValue, nil)
			return
		}
		b.postRate(ctx, chatID, lang, T, c, v)
		return
	}
	b.send(chatID, T.AskRating, tg.InlineKB(rateRow(lang)))
}

func (b *Bot) postRate(ctx context.Context, chatID int64, lang string, T i18n.Msgs, c *state.Chat, v int) {
	on, err := b.client(c.ApiToken).PostRating(ctx, c.UserID, v, "")
	if err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	b.send(chatID, fmt.Sprintf(T.Rated, v)+" "+fmt.Sprintf(T.RatedOn, on), nil)
}

func (b *Bot) onCallback(ctx context.Context, cb *tg.CallbackQ) {
	if cb.Message == nil || cb.Message.Chat == nil {
		return
	}
	chatID := cb.Message.Chat.ID
	lang := "en"
	if cb.From != nil && cb.From.LanguageCode != "" {
		lang = cb.From.LanguageCode
	}
	T := i18n.Get(lang)
	_ = b.tg.AnswerCallback(ctx, cb.ID, "")

	if v, ok := strings.CutPrefix(cb.Data, "rate:"); ok {
		if c, ok2 := b.st.Get(chatID); ok2 {
			n, err := strconv.Atoi(v)
			if err == nil && n >= 0 && n <= 100 {
				b.postRate(ctx, chatID, lang, T, c, n)
				return
			}
		}
		b.send(chatID, T.NotLinked, nil)
	}
}

// ---- /conditions ----

func (b *Bot) onConditions(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	b.tg.SendChatAction(ctx, chatID, "typing")
	cs, err := b.client(c.ApiToken).Conditions(ctx, c.UserID)
	if err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	if cs.DayIndex == nil {
		b.send(chatID, T.NoConditions, nil)
		return
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, T.ConditionsHdr, cs.DayIndex.Score)
	if cs.Weather != nil {
		fmt.Fprintf(&sb, "\n🌡 %.1f °C · 💧 %.0f%% · 📊 %.0f гПа (тренд %+.1f/3ч)",
			cs.Weather.TemperatureC, cs.Weather.HumidityPct,
			cs.Weather.PressureMSLHpa, cs.Weather.PressureTrend3h)
		fmt.Fprintf(&sb, "\n💨 %.0f км/ч · ☀️ UV %.1f", cs.Weather.WindSpeedKmh, cs.Weather.UVIndex)
	}
	if cs.AirQuality != nil {
		fmt.Fprintf(&sb, "\n🌫 EAQI %.0f · PM2.5 %.1f", cs.AirQuality.EuropeanAQI, cs.AirQuality.PM25)
	}
	if cs.Astro != nil {
		fmt.Fprintf(&sb, "\n🌙 %s (%.0f%%) · ♌ %s · ℞×%d",
			i18n.PhaseLabel(lang, cs.Astro.MoonPhase), cs.Astro.MoonIllumination*100,
			cs.Astro.SunSign, cs.Astro.RetroCount)
	}
	if len(cs.DayIndex.Factors) > 0 {
		sb.WriteString("\n\n—")
		for _, f := range cs.DayIndex.Factors {
			fmt.Fprintf(&sb, "\n%s: %s%.1f", i18n.FactorLabel(lang, f.Name), sign(f.Delta), f.Delta)
		}
	}
	b.send(chatID, sb.String(), nil)
}

func sign(v float64) string {
	if v > 0 {
		return "−" // штраф — визуально минус
	}
	return "+"
}

// ---- /forecast ----

func (b *Bot) onForecast(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	b.tg.SendChatAction(ctx, chatID, "typing")
	f, err := b.client(c.ApiToken).Forecast(ctx, c.UserID)
	if err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	tm := f.Tomorrow
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(T.ForecastHdr, tm.Date))
	phase := ""
	retro := 0
	if tm.Astro != nil {
		phase = i18n.PhaseLabel(lang, tm.Astro.MoonPhase)
		retro = tm.Astro.RetroCount
	}
	var di float64
	if tm.DayIndex != nil {
		di = tm.DayIndex.Score
	}
	fmt.Fprintf(&sb, "\n"+T.ForecastBody,
		f.Prediction.Value, i18n.ConfidenceLabel(lang, f.Prediction.Confidence),
		f.Prediction.Method, f.Prediction.RangeLow, f.Prediction.RangeHigh,
		f.Model.Samples, f.Model.R2, tm.TempMinC, tm.TempMaxC, di, phase, retro)
	b.send(chatID, sb.String(), nil)
}

// ---- /horoscope ----

func (b *Bot) onHoroscope(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	b.tg.SendChatAction(ctx, chatID, "typing")
	h, err := b.client(c.ApiToken).Horoscope(ctx, c.UserID)
	if err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	b.send(chatID, fmt.Sprintf(T.HoroscopeHdr, strings.ToUpper(h.Sign[:1])+h.Sign[1:], h.Horoscope.Date)+
		"\n"+h.Horoscope.Horoscope, nil)
}

// ---- /profile ----

func (b *Bot) onProfile(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	b.tg.SendChatAction(ctx, chatID, "typing")
	p, err := b.client(c.ApiToken).Profile(ctx, c.UserID)
	if err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	if len(p.Factors) == 0 {
		b.send(chatID, T.ProfileLow, nil)
		return
	}
	var sb strings.Builder
	sb.WriteString(T.ProfileHdr)
	for i, f := range p.Factors {
		if i >= 5 {
			break
		}
		fmt.Fprintf(&sb, "\n%d. %s — impact %.2f", i+1, f.Label, f.Impact)
	}
	b.send(chatID, sb.String(), nil)
}

// ---- /export ----

func (b *Bot) onExport(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	b.tg.SendChatAction(ctx, chatID, "upload_document")
	raw, err := b.client(c.ApiToken).ExportJSON(ctx, c.UserID)
	if err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	// Отправка файла: используем sendDocument с multipart.
	ctx2, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := b.tg.SendDocument(ctx2, chatID, "psp_export.json", "application/json", raw); err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
	}
}

// ---- /setbirthdate ----

func (b *Bot) onSetBirth(ctx context.Context, chatID int64, lang string, T i18n.Msgs, text string) {
	if _, ok := b.st.Get(chatID); !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	parts := strings.Fields(text)
	if len(parts) != 2 {
		b.send(chatID, T.BirthInvalid, nil)
		return
	}
	b.saveBirth(ctx, chatID, lang, T, parts[1])
}

func (b *Bot) saveBirth(ctx context.Context, chatID int64, lang string, T i18n.Msgs, date string) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		b.send(chatID, T.BirthInvalid, nil)
		return
	}
	u, err := b.client(c.ApiToken).PatchUser(ctx, c.UserID, map[string]any{"birth_date": date})
	if err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	b.dropSess(chatID)
	b.send(chatID, fmt.Sprintf(T.BirthSaved, u.SunSign), tg.RemoveKB())
}

// ---- /digest ----

func (b *Bot) onDigest(ctx context.Context, chatID int64, lang string, T i18n.Msgs, text string) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	parts := strings.Fields(text)
	newHour := c.DigestHour
	if len(parts) == 2 {
		if parts[1] == "off" {
			newHour = -1
		} else if v, err := strconv.Atoi(parts[1]); err == nil && v >= 0 && v <= 23 {
			newHour = v
		}
	}
	if err := b.st.Update(chatID, func(ch *state.Chat) { ch.DigestHour = newHour }); err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	state := "off"
	if newHour >= 0 {
		state = fmt.Sprintf("%02d:00", newHour)
	}
	b.send(chatID, fmt.Sprintf(T.SetDigest, state), nil)
}

// ---- /unlink ----

func (b *Bot) onUnlink(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	if _, ok := b.st.Get(chatID); !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	_ = b.st.Delete(chatID)
	b.dropSess(chatID)
	b.send(chatID, T.Unlinked, tg.RemoveKB())
}

// ---- дайджест-тикер ----

// RunDigest — раз в минуту проверяет всем ли чатам пора послать
// утренний дайджест (по местному времени чата, час DigestHour).
func (b *Bot) RunDigest(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.digestPass(ctx)
		}
	}
}

func (b *Bot) digestPass(ctx context.Context) {
	for _, c := range b.st.All() {
		if c.DigestHour < 0 {
			continue
		}
		// местное время чата берём из профиля пользователя бэкенда
		u, err := b.client(c.ApiToken).GetUser(ctx, c.UserID)
		if err != nil {
			continue
		}
		loc, err := time.LoadLocation(tzOrUTC(u.Timezone))
		if err != nil {
			continue
		}
		now := time.Now().In(loc)
		if now.Hour() < c.DigestHour {
			continue
		}
		today := now.Format("2006-01-02")
		if c.LastDigestOn == today {
			continue
		}
		T := i18n.Get(c.Locale)
		cs, err := b.client(c.ApiToken).Conditions(ctx, c.UserID)
		if err != nil || cs.DayIndex == nil {
			continue // попробуем на следующем тике
		}
		msg := fmt.Sprintf(T.DigestMorning, c.Name, cs.DayIndex.Score) + "\n" + T.DigestPrompt
		b.send(c.ChatID, msg, nil)
		_ = b.st.Update(c.ChatID, func(ch *state.Chat) { ch.LastDigestOn = today })
	}
}

func tzOrUTC(tz string) string {
	if tz == "" || tz == "auto" {
		return "UTC"
	}
	return tz
}
