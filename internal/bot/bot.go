// Package bot — диалоговая логика: регистрация, команды, дайджест.
// Все «лицевые» сообщения — Rich Messages (Bot API 10.3) с автоматическим
// фолбэком на классический sendMessage HTML для старых серверов.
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
		b.onHelp(ctx, chatID, lang, T)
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
				b.sendRich(chatID, helpRich(lang, T), tg.RemoveKB())
				b.sendMenu(chatID, lang, T)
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

// sendRich — rich-сообщение с автоматическим фолбэком.
func (b *Bot) sendRich(chatID int64, html string, markup *tg.ReplyMarkup) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = b.tg.SendRichOrFallback(ctx, chatID, html, markup)
}

// sendMenu — постоянное quick-menu (inline-кнопки под сообщением).
func (b *Bot) sendMenu(chatID int64, lang string, T i18n.Msgs) {
	b.send(chatID, T.MenuConditions+" · "+T.MenuRate+" · "+T.MenuForecast, quickMenu(T))
}

func quickMenu(T i18n.Msgs) *tg.ReplyMarkup {
	return tg.InlineKB([]tg.InlineButton{
		{Text: T.MenuConditions, Data: "cond"},
		{Text: T.MenuRate, Data: "rate"},
		{Text: T.MenuForecast, Data: "fc"},
	})
}

// helpRich — rich-версия справки (после регистрации/skip).
func helpRich(lang string, T i18n.Msgs) string {
	ru := i18n.Norm(lang) == "ru"
	h, _ := tg.Heading(2, T.HelpHeader)
	items := []string{
		tg.UnsafeRaw(tg.Bold("/conditions") + " — " + condWhat(ru)),
		tg.UnsafeRaw(tg.Bold("/rate") + " — " + rateWhat(ru)),
		tg.UnsafeRaw(tg.Bold("/forecast") + " — " + fcWhat(ru)),
		tg.UnsafeRaw(tg.Bold("/horoscope") + " — " + horoWhat(ru)),
	}
	return h + tg.ListBullet(items) + tg.Paragraph(ready(ru))
}

func condWhat(ru bool) string {
	if ru {
		return "качество дня прямо сейчас"
	}
	return "day quality right now"
}

func rateWhat(ru bool) string {
	if ru {
		return "оценить самочувствие 0–100"
	}
	return "rate how you feel 0–100"
}

func fcWhat(ru bool) string {
	if ru {
		return "прогноз на завтра"
	}
	return "tomorrow's forecast"
}

func horoWhat(ru bool) string {
	if ru {
		return "твой гороскоп"
	}
	return "your horoscope"
}

func ready(ru bool) string {
	if ru {
		return "Готов! Жми кнопки ниже 👇"
	}
	return "Ready! Tap the buttons below 👇"
}

func (b *Bot) client(tok string) *api.Client { return api.NewClient(b.api, tok) }

// ---- /start ----

// welcomeRich — rich-приветствие нового пользователя (прототип A).
func welcomeRich(lang string, T i18n.Msgs) string {
	ru := i18n.Norm(lang) == "ru"
	h, _ := tg.Heading(1, T.WelcomeNew)
	p1, p2 := welcomeTexts(ru)
	items := []string{
		tg.UnsafeRaw(tg.Bold("/conditions") + " — " + condWhat(ru)),
		tg.UnsafeRaw(tg.Bold("/rate") + " — " + rateWhat(ru)),
		tg.UnsafeRaw(tg.Bold("/forecast") + " — " + fcWhat(ru)),
	}
	return h + tg.Paragraph(p1) + tg.Paragraph(p2) + tg.ListBullet(items) + tg.Paragraph(T.AskName)
}

func welcomeTexts(ru bool) (string, string) {
	if ru {
		return "Я слежу за всем, что природа делает с твоим самочувствием: погодой и скачками давления, качеством воздуха и пыльцой, магнитными бурями — даже фазами Луны.",
			"Каждый день я оцениваю качество дня по шкале 0–100, учусь на твоих оценках и предсказываю, как ты будешь чувствовать себя завтра."
	}
	return "I track everything nature does to your well-being: weather and pressure jumps, air quality and pollen, geomagnetic storms — even the phases of the Moon.",
		"Every day I score the day 0–100, learn from your ratings, and predict how you'll feel tomorrow."
}

func (b *Bot) onStart(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	if c, ok := b.st.Get(chatID); ok {
		h, _ := tg.Heading(1, fmt.Sprintf(T.WelcomeLinked, c.Name))
		b.sendRich(chatID, h+tg.Paragraph(ready(i18n.Norm(lang) == "ru")), tg.RemoveKB())
		b.sendMenu(chatID, lang, T)
		return
	}
	s := b.sess(chatID)
	b.mu.Lock()
	s.stage = "name"
	s.locale = i18n.Norm(lang)
	b.mu.Unlock()
	b.sendRich(chatID, welcomeRich(lang, T), tg.RemoveKB())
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
	// rich-подтверждение профиля (заголовок + пояс + токен)
	ru := i18n.Norm(lang) == "ru"
	h, _ := tg.Heading(2, T.Linked)
	tzLine := fmt.Sprintf("%s: %s", timeZoneWord(ru), u.Timezone)
	tokLine := tokenLine(ru)
	html := h + tg.Paragraph(tzLine) +
		"<p>" + tg.UnsafeRaw(tokLine+" "+tg.Code(tok)) + "</p>"
	b.sendRich(chatID, html, nil)
	// мягкий шаг: дата рождения
	s2 := b.sess(chatID)
	b.mu.Lock()
	s2.stage = "birth"
	s2.name = name
	b.mu.Unlock()
	b.send(chatID, T.AskBirthDate, tg.ReplyKB([]tg.ReplyButton{{Text: skipBtn(lang)}}))
}

func timeZoneWord(ru bool) string {
	if ru {
		return "Часовой пояс"
	}
	return "Time zone"
}

func tokenLine(ru bool) string {
	if ru {
		return "Твой API-токен (сохрани его):"
	}
	return "Your API token (keep it safe):"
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

// postRate — rich-подтверждение оценки (прототип D).
func (b *Bot) postRate(ctx context.Context, chatID int64, lang string, T i18n.Msgs, c *state.Chat, v int) {
	on, err := b.client(c.ApiToken).PostRating(ctx, c.UserID, v, "")
	if err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	head := UnsafeRawTxt(tg.Bold(fmt.Sprintf(T.Rated, v)) + " · " + fmt.Sprintf(T.RatedOn, on.RatedOn))
	thanks := tg.Paragraph(tg.Italic(fmt.Sprintf(T.RatedThanks, on.ID)))
	motiv := tg.Paragraph(tg.Italic(T.Motivators[time.Now().YearDay()%3]))
	b.sendRich(chatID, head+thanks+tg.Divider()+motiv, nil)
}

// UnsafeRawTxt — синоним для читаемости (составной абзац).
func UnsafeRawTxt(html string) string { return "<p>" + html + "</p>" }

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
		return
	}
	switch cb.Data {
	case "cond":
		b.onConditions(ctx, chatID, lang, T)
	case "fc":
		b.onForecast(ctx, chatID, lang, T)
	case "rate":
		if _, ok := b.st.Get(chatID); ok {
			b.send(chatID, T.AskRating, tg.InlineKB(rateRow(lang)))
		} else {
			b.send(chatID, T.NotLinked, nil)
		}
	}
}

// ---- /conditions ----

// onConditions — rich-карточка дня (прототип B).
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
	ru := i18n.Norm(lang) == "ru"
	h, _ := tg.Heading(1, fmt.Sprintf(T.ConditionsHdr, cs.DayIndex.Score))

	// астро-строка курсивом
	var astroLine string
	if cs.Astro != nil {
		astroLine = tg.Paragraph(tg.Italic(fmt.Sprintf(astroLineFmt(ru),
			i18n.SignEmoji(lang, cs.Astro.SunSign),
			i18n.PhaseLabel(lang, cs.Astro.MoonPhase),
			cs.Astro.MoonIllumination*100, cs.Astro.RetroCount)))
	}

	// таблица условий — только непустые секции
	var rows [][]string
	if ru {
		rows = append(rows, []string{"Показатель", "Значение"})
	} else {
		rows = append(rows, []string{"Metric", "Value"})
	}
	if cs.Weather != nil {
		w := cs.Weather
		rows = append(rows,
			[]string{"🌡 " + tempWord(ru), fmt.Sprintf("%+.1f °C", w.TemperatureC)},
			[]string{"💧 " + humWord(ru), fmt.Sprintf("%.0f %%", w.HumidityPct)},
			[]string{"⏲ " + pressWord(ru), fmt.Sprintf(pressValFmt(ru), w.PressureMSLHpa, w.PressureTrend3h)},
			[]string{"💨 " + windWord(ru), fmt.Sprintf("%.0f км/ч", w.WindSpeedKmh)},
			[]string{"☀️ " + uvWord(ru), fmt.Sprintf("%.1f", w.UVIndex)},
		)
	}
	if cs.AirQuality != nil {
		rows = append(rows,
			[]string{"🌫 EAQI", fmt.Sprintf("%.0f", cs.AirQuality.EuropeanAQI)},
			[]string{"🌫 PM2.5", fmt.Sprintf("%.1f мкг/м³", cs.AirQuality.PM25)},
		)
	}
	table := tg.Table(rows, tg.TableOpts{HeaderFirstRow: true, Striped: true, Bordered: true})

	// факторы — раскрываемая цитата
	var factors string
	if len(cs.DayIndex.Factors) > 0 {
		var sb strings.Builder
		sb.WriteString(T.FactorsTitle + "\n")
		for _, f := range cs.DayIndex.Factors {
			fmt.Fprintf(&sb, "• %s: %s%.1f\n", i18n.FactorLabel(lang, f.Name), sign(f.Delta), f.Delta)
		}
		factors = tg.Blockquote(strings.TrimSuffix(sb.String(), "\n"), true)
	}

	b.sendRich(chatID, h+astroLine+table+factors+tg.Footer(T.ConditionsFoot), nil)
}

func astroLineFmt(ru bool) string {
	if ru {
		return "☀️ Солнце в %s · 🌙 %s (%.0f%%) · ℞ ретроградных: %d"
	}
	return "☀️ Sun in %s · 🌙 %s (%.0f%%) · ℞ retrograde: %d"
}

func tempWord(ru bool) string {
	if ru {
		return "Температура"
	}
	return "Temperature"
}

func humWord(ru bool) string {
	if ru {
		return "Влажность"
	}
	return "Humidity"
}

func pressWord(ru bool) string {
	if ru {
		return "Давление"
	}
	return "Pressure"
}

func pressValFmt(ru bool) string {
	if ru {
		return "%.1f гПа (%+.1f/3ч)"
	}
	return "%.1f hPa (%+.1f/3h)"
}

func windWord(ru bool) string {
	if ru {
		return "Ветер"
	}
	return "Wind"
}

func uvWord(ru bool) string {
	if ru {
		return "УФ-индекс"
	}
	return "UV index"
}

func sign(v float64) string {
	if v > 0 {
		return "−" // штраф — визуально минус
	}
	return "+"
}

// ---- /forecast ----

// onForecast — rich-прогноз (прототип C).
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
	ru := i18n.Norm(lang) == "ru"
	tm := f.Tomorrow
	h, _ := tg.Heading(1, fmt.Sprintf(T.ForecastHdr, tm.Date))

	body := tg.Blockquote(fmt.Sprintf(T.ForecastBody,
		f.Prediction.Value,
		i18n.ConfidenceLabel(lang, f.Prediction.Confidence),
		f.Prediction.Method,
		f.Prediction.RangeLow, f.Prediction.RangeHigh), false)

	phase, retro := "", 0
	if tm.Astro != nil {
		phase = i18n.PhaseLabel(lang, tm.Astro.MoonPhase)
		retro = tm.Astro.RetroCount
	}
	var di float64
	if tm.DayIndex != nil {
		di = tm.DayIndex.Score
	}
	var rows [][]string
	if ru {
		rows = append(rows, []string{"Завтра", "Прогноз"})
	} else {
		rows = append(rows, []string{"Tomorrow", "Forecast"})
	}
	rows = append(rows,
		[]string{"🌡 " + tempWord(ru), fmt.Sprintf("%.1f…%.1f °C", tm.TempMinC, tm.TempMaxC)},
		[]string{"✨ " + dayIdxWord(ru), fmt.Sprintf("%.1f", di)},
		[]string{"🌙 " + moonWord(ru), phase},
		[]string{"℞ " + retroWord(ru), fmt.Sprintf("%d", retro)},
	)
	table := tg.Table(rows, tg.TableOpts{HeaderFirstRow: true, Striped: true, Bordered: true})

	how := tg.Details(howSummary(ru),
		fmt.Sprintf(T.ForecastHow, f.Model.Samples)+"\n"+
			fmt.Sprintf(T.ComingTomorrow, 5), false)

	b.sendRich(chatID, h+body+table+how, nil)
}

func dayIdxWord(ru bool) string {
	if ru {
		return "Индекс дня"
	}
	return "Day index"
}

func moonWord(ru bool) string {
	if ru {
		return "Луна"
	}
	return "Moon"
}

func retroWord(ru bool) string {
	if ru {
		return "Ретроградных"
	}
	return "Retrograde"
}

func howSummary(ru bool) string {
	if ru {
		return "Как считается 🧮"
	}
	return "How it's computed 🧮"
}

// ---- /horoscope ----

// onHoroscope — rich-гороскоп (прототип E).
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
	hdr, _ := tg.Heading(1, fmt.Sprintf(T.HoroscopeHdr, i18n.SignEmoji(lang, h.Sign), h.Horoscope.Date))
	b.sendRich(chatID, hdr+tg.Blockquote(h.Horoscope.Horoscope, false)+tg.Footer(T.HoroscopeFoot), nil)
}

// ---- /profile ----

// onProfile — rich-профиль (прототип F).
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
	h, _ := tg.Heading(1, T.ProfileHdr)
	var items []string
	for i, f := range p.Factors {
		if i >= 5 {
			break
		}
		items = append(items, tg.UnsafeRaw(tg.Bold(f.Label)+" — impact "+fmt.Sprintf("%.2f", f.Impact)))
	}
	foot := tg.Paragraph(tg.Italic(fmt.Sprintf(T.ProfileFoot, p.Count)))
	b.sendRich(chatID, h+tg.ListOrdered(items, 1)+foot, nil)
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
	h, _ := tg.Heading(2, fmt.Sprintf(T.BirthSaved, i18n.SignEmoji(lang, u.SunSign)))
	b.sendRich(chatID, h+tg.Paragraph(ready(i18n.Norm(lang) == "ru")), tg.RemoveKB())
	b.sendMenu(chatID, lang, T)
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

// ---- /help ----

func (b *Bot) onHelp(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	if _, ok := b.st.Get(chatID); ok {
		b.sendRich(chatID, helpRich(lang, T), tg.RemoveKB())
		b.sendMenu(chatID, lang, T)
		return
	}
	b.send(chatID, T.HelpHeader+"\n"+T.HelpBody, tg.RemoveKB())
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

// digestPass — rich-дайджест (прототип G).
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
		h, _ := tg.Heading(1, fmt.Sprintf(T.DigestMorning, c.Name, cs.DayIndex.Score))
		var quote string
		if len(cs.DayIndex.Factors) > 0 {
			var sb strings.Builder
			for i, f := range cs.DayIndex.Factors {
				if i >= 3 {
					break
				}
				fmt.Fprintf(&sb, "• %s: %s%.1f\n", i18n.FactorLabel(c.Locale, f.Name), sign(f.Delta), f.Delta)
			}
			quote = tg.Blockquote(strings.TrimSuffix(sb.String(), "\n"), false)
		}
		html := h + quote + tg.Paragraph(T.DigestPrompt) +
			tg.Paragraph(tg.Italic(T.DigestFoot))
		b.sendRich(c.ChatID, html, nil)
		_ = b.st.Update(c.ChatID, func(ch *state.Chat) { ch.LastDigestOn = today })
	}
}

func tzOrUTC(tz string) string {
	if tz == "" || tz == "auto" {
		return "UTC"
	}
	return tz
}
