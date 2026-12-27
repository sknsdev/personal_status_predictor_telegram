// Package bot — диалоговая логика: регистрация, команды, меню, напоминания.
// Все «лицевые» сообщения — Rich Messages (Bot API 10.3) с автоматическим
// фолбэком на классический sendMessage HTML для старых серверов.
package bot

import (
	"context"
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"pspbot/internal/api"
	"pspbot/internal/i18n"
	"pspbot/internal/state"
	"pspbot/internal/tg"
)

// Дефолтные часы напоминаний: новые регистрации получают их включёнными,
// легаси-чатам предлагаем включить через rem-оффер.
const (
	defDigestHour = 8
	defRateHour   = 21
)

type Bot struct {
	tg   *tg.Client
	api  string // базовый URL PSP-бэкенда
	st   *state.Store
	poll int

	mu       sync.Mutex
	sessions map[int64]*session // только in-memory диалоги регистрации

	// now — источник времени (переопределяется в тестах).
	now func() time.Time

	// loadTZ — загрузчик таймзон (переопределяется в тестах); в проде
	// time.LoadLocation — база зон встроена в бинарник через time/tzdata.
	loadTZ     func(name string) (*time.Location, error)
	tzWarned   map[int64]bool // чаты, чья ошибка таймзоны уже залогирована
	authWarned map[int64]bool // чаты, чья отозванная сессия уже залогирована
}

type session struct {
	stage  string // "name" | "location" | "birth" | "ratecustom"
	name   string
	locale string
}

func New(tgc *tg.Client, apiBase string, st *state.Store, pollSec int) *Bot {
	return &Bot{
		tg: tgc, api: apiBase, st: st, poll: pollSec,
		sessions:   map[int64]*session{},
		now:        time.Now,
		loadTZ:     time.LoadLocation,
		tzWarned:   map[int64]bool{},
		authWarned: map[int64]bool{},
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

// warnAuthOnce — отозванная сессия: логируем один раз на чат, чтобы
// планировщик не спамил ошибкой каждую минуту.
func (b *Bot) warnAuthOnce(chatID int64, pass string, err error) {
	b.mu.Lock()
	warned := b.authWarned[chatID]
	if !warned {
		b.authWarned[chatID] = true
	}
	b.mu.Unlock()
	if !warned {
		log.Printf("%s: chat %d: session revoked (%v) — skipping until re-linked", pass, chatID, err)
	}
}

func (b *Bot) clearAuthWarn(chatID int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.authWarned, chatID)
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
	// Легаси-оффер: один раз предлагаем включить напоминания чатам,
	// зарегистрированным до того, как напоминания появились.
	b.maybeRemOffer(chatID, T)
	cmd, arg := parseCmd(text)
	switch {
	case cmd == "/start":
		if arg != "" {
			b.onLink(ctx, chatID, lang, T, arg)
		} else {
			b.onStart(ctx, chatID, lang, T)
		}
	case cmd == "/link":
		b.onLink(ctx, chatID, lang, T, arg)
	case cmd == "/rate":
		b.onRate(ctx, chatID, lang, T, text)
	case cmd == "/conditions":
		b.onConditions(ctx, chatID, lang, T)
	case cmd == "/forecast":
		b.onForecast(ctx, chatID, lang, T)
	case cmd == "/horoscope":
		b.onHoroscope(ctx, chatID, lang, T)
	case cmd == "/profile":
		b.onProfile(ctx, chatID, lang, T)
	case cmd == "/export":
		b.onExport(ctx, chatID, lang, T)
	case cmd == "/setbirthdate":
		b.onSetBirth(ctx, chatID, lang, T, text)
	case cmd == "/digest":
		// ручной алиас: открываем панель настроек напоминаний
		b.onSettings(ctx, chatID, lang, T)
	case cmd == "/unlink":
		b.onUnlink(ctx, chatID, lang, T)
	case cmd == "/help":
		b.onHelp(ctx, chatID, lang, T)
	default:
		// свободный текст: сессионные стадии приоритетны (регистрация!),
		// затем кнопки постоянного меню, затем подсказка.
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
				b.sendRich(chatID, helpRich(lang, T), mainMenu(lang))
				return
			}
			b.saveBirth(ctx, chatID, lang, T, text)
			return
		}
		if stage == "ratecustom" {
			b.onRateCustomText(ctx, chatID, lang, T, text)
			return
		}
		if act := menuAction(text); act != "" {
			if _, ok := b.st.Get(chatID); !ok {
				b.send(chatID, T.NotLinkedMenu, nil)
				return
			}
			switch act {
			case "now":
				b.onConditions(ctx, chatID, lang, T)
			case "rate":
				b.send(chatID, T.AskRating, tg.InlineKB(rateRow(lang)))
			case "forecast":
				b.onForecast(ctx, chatID, lang, T)
			case "horoscope":
				b.onHoroscope(ctx, chatID, lang, T)
			case "profile":
				b.onProfile(ctx, chatID, lang, T)
			case "history":
				b.onHistory(ctx, chatID, lang, T)
			case "export":
				b.onExport(ctx, chatID, lang, T)
			case "settings":
				b.onSettings(ctx, chatID, lang, T)
			case "help":
				b.sendRich(chatID, helpRich(lang, T), mainMenu(lang))
			case "more":
				b.send(chatID, T.MorePanel, moreMenu(lang))
			case "back":
				b.send(chatID, ready(i18n.Norm(lang) == "ru"), mainMenu(lang))
			}
			return
		}
		b.send(chatID, T.NotLinked+"\n"+T.HelpHeader+"\n"+T.HelpBody, nil)
	}
}

// parseCmd разбирает команду Telegram: "/start@psp_bot CODE" →
// ("/start", "CODE"). Без ведущего "/" возвращает пустую команду.
func parseCmd(text string) (cmd, arg string) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return "", ""
	}
	if i := strings.IndexAny(text, " \t\r\n"); i >= 0 {
		cmd, arg = text[:i], strings.TrimSpace(text[i:])
	} else {
		cmd = text
	}
	if i := strings.IndexByte(cmd, '@'); i >= 0 {
		cmd = cmd[:i]
	}
	return strings.ToLower(cmd), arg
}

// menuAction сопоставляет текст кнопки (любого языка) с действием меню.
func menuAction(text string) string {
	ru, en := i18n.Get("ru"), i18n.Get("en")
	switch text {
	case ru.BtnNow, en.BtnNow:
		return "now"
	case ru.BtnRate, en.BtnRate:
		return "rate"
	case ru.BtnForecast, en.BtnForecast:
		return "forecast"
	case ru.BtnHoroscope, en.BtnHoroscope:
		return "horoscope"
	case ru.BtnProfile, en.BtnProfile:
		return "profile"
	case ru.BtnMore, en.BtnMore:
		return "more"
	case ru.BtnHistory, en.BtnHistory:
		return "history"
	case ru.BtnExport, en.BtnExport:
		return "export"
	case ru.BtnSettings, en.BtnSettings:
		return "settings"
	case ru.BtnHelp, en.BtnHelp:
		return "help"
	case ru.BtnBack, en.BtnBack:
		return "back"
	}
	return ""
}

// mainMenu — постоянная reply-клавиатура (не скрывается после сообщения).
func mainMenu(lang string) *tg.ReplyMarkup {
	T := i18n.Get(lang)
	return tg.ReplyMenuKB(
		[]tg.ReplyButton{{Text: T.BtnNow}, {Text: T.BtnRate}, {Text: T.BtnForecast}},
		[]tg.ReplyButton{{Text: T.BtnHoroscope}, {Text: T.BtnProfile}, {Text: T.BtnMore}},
	)
}

// moreMenu — вторая панель («☰ Ещё»).
func moreMenu(lang string) *tg.ReplyMarkup {
	T := i18n.Get(lang)
	return tg.ReplyMenuKB(
		[]tg.ReplyButton{{Text: T.BtnHistory}, {Text: T.BtnExport}, {Text: T.BtnSettings}},
		[]tg.ReplyButton{{Text: T.BtnHelp}, {Text: T.BtnBack}},
	)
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

func (b *Bot) send(chatID int64, text string, markup *tg.ReplyMarkup) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return b.tg.SendMessage(ctx, chatID, text, markup)
}

// sendRich — rich-сообщение с автоматическим фолбэком.
func (b *Bot) sendRich(chatID int64, html string, markup *tg.ReplyMarkup) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return b.tg.SendRichOrFallback(ctx, chatID, html, markup)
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
		tg.UnsafeRaw(tg.Bold("/link") + " — " + linkWhat(ru)),
	}
	return h + tg.ListBullet(items) + tg.Paragraph(ready(ru))
}

func linkWhat(ru bool) string {
	if ru {
		return "привязать существующий аккаунт PSP по коду из настроек приложения"
	}
	return "link an existing PSP account with a code from app Settings"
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

// UnsafeRawTxt — синоним для читаемости (составной абзац).
func UnsafeRawTxt(html string) string { return "<p>" + html + "</p>" }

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
		b.sendRich(chatID, h+tg.Paragraph(ready(i18n.Norm(lang) == "ru")), mainMenu(lang))
		return
	}
	s := b.sess(chatID)
	b.mu.Lock()
	s.stage = "name"
	s.locale = i18n.Norm(lang)
	b.mu.Unlock()
	b.sendRich(chatID, welcomeRich(lang, T), tg.RemoveKB())
}

// onLink — привязка существующего аккаунта PSP по одноразовому коду из
// приложения (/link CODE или /start CODE). Без кода — подсказка.
func (b *Bot) onLink(ctx context.Context, chatID int64, lang string, T i18n.Msgs, code string) {
	if c, ok := b.st.Get(chatID); ok {
		b.send(chatID, fmt.Sprintf(T.AlreadyLinked, c.UserID), nil)
		return
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		b.send(chatID, T.LinkUsage, nil)
		return
	}
	u, tok, err := b.client("").RedeemTelegramLink(ctx, code)
	if err != nil {
		status := api.HTTPStatus(err)
		if api.IsCode(err, "telegram_code_invalid") || status == http.StatusBadRequest || status == http.StatusNotFound {
			b.send(chatID, T.LinkInvalid, nil)
		} else {
			b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		}
		return
	}
	chat := &state.Chat{
		ChatID: chatID, UserID: u.ID, ApiToken: tok, Name: u.Name,
		Locale:     i18n.Norm(lang),
		DigestHour: defDigestHour, RateHour: defRateHour,
		RemOffered: true,
	}
	if err := b.st.Put(chat); err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	b.dropSess(chatID)
	b.clearAuthWarn(chatID)
	h, _ := tg.Heading(2, T.LinkSuccessHdr)
	name := u.Name
	if name == "" {
		name = "PSP"
	}
	b.sendRich(chatID, h+tg.Paragraph(fmt.Sprintf(T.LinkSuccess, name)), mainMenu(lang))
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
		Locale:     i18n.Norm(lang),
		DigestHour: defDigestHour, RateHour: defRateHour,
		RemOffered: true, // дефолты уже включены — легаси-оффер не нужен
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
	html += tg.Paragraph(T.RemindersDefault)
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

// ---- оценка самочувствия ----

func rateRow(lang string) []tg.InlineButton {
	var row []tg.InlineButton
	for _, v := range []int{10, 30, 50, 70, 90} {
		row = append(row, tg.InlineButton{Text: fmt.Sprintf("%d", v), Data: fmt.Sprintf("rate:%d", v)})
	}
	return row
}

// qrateKB — кнопки вечерней быстрой оценки (2+2+1).
func qrateKB(T i18n.Msgs) *tg.ReplyMarkup {
	return tg.InlineKB(
		[]tg.InlineButton{
			{Text: fmt.Sprintf(T.QrateGreat, 90), Data: "qrate:90"},
			{Text: fmt.Sprintf(T.QrateGood, 75), Data: "qrate:75"},
		},
		[]tg.InlineButton{
			{Text: fmt.Sprintf(T.QrateSoSo, 50), Data: "qrate:50"},
			{Text: fmt.Sprintf(T.QrateBad, 30), Data: "qrate:30"},
		},
		[]tg.InlineButton{{Text: T.QrateCustom, Data: "qrate:custom"}},
	)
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
	thanks := UnsafeRawTxt(tg.Italic(fmt.Sprintf(T.RatedThanks, on.ID)))
	motiv := UnsafeRawTxt(tg.Italic(T.Motivators[b.now().YearDay()%3]))
	b.sendRich(chatID, head+thanks+tg.Divider()+motiv, nil)
}

// postQuickRate — короткий ответ на вечернюю быструю оценку (qrate:N).
func (b *Bot) postQuickRate(ctx context.Context, chatID int64, lang string, T i18n.Msgs, c *state.Chat, v int) {
	if _, err := b.client(c.ApiToken).PostRating(ctx, c.UserID, v, ""); err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	var msg string
	switch v {
	case 90:
		msg = fmt.Sprintf(T.QrateThanks90, v)
	case 75:
		msg = fmt.Sprintf(T.QrateThanks75, v)
	case 50:
		msg = fmt.Sprintf(T.QrateThanks50, v)
	case 30:
		msg = fmt.Sprintf(T.QrateThanks30, v)
	default:
		msg = fmt.Sprintf(T.Rated, v)
	}
	b.send(chatID, msg, nil)
}

// onRateCustomText — стадия «оценить точнее»: число 0–100, skip/пропустить.
func (b *Bot) onRateCustomText(ctx context.Context, chatID int64, lang string, T i18n.Msgs, text string) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	low := strings.ToLower(strings.TrimSpace(text))
	if low == "skip" || low == "пропустить" {
		b.dropSess(chatID)
		b.send(chatID, T.QrateSkipped, nil)
		return
	}
	if v, err := strconv.Atoi(low); err == nil && v >= 0 && v <= 100 {
		b.dropSess(chatID)
		b.postRate(ctx, chatID, lang, T, c, v)
		return
	}
	b.send(chatID, T.QrateCustomAsk, nil)
}

// ---- callback-кнопки ----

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
	// вечерняя быстрая оценка
	if v, ok := strings.CutPrefix(cb.Data, "qrate:"); ok {
		c, ok2 := b.st.Get(chatID)
		if !ok2 {
			b.send(chatID, T.NotLinked, nil)
			return
		}
		if v == "custom" {
			s := b.sess(chatID)
			b.mu.Lock()
			s.stage = "ratecustom"
			b.mu.Unlock()
			b.send(chatID, T.QrateCustomAsk, nil)
			return
		}
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 100 {
			b.postQuickRate(ctx, chatID, lang, T, c, n)
		}
		return
	}
	// настройка утреннего дайджеста
	if v, ok := strings.CutPrefix(cb.Data, "md:"); ok {
		c, ok2 := b.st.Get(chatID)
		if !ok2 {
			b.send(chatID, T.NotLinked, nil)
			return
		}
		if v == "off" {
			_ = b.st.Update(chatID, func(ch *state.Chat) { ch.DigestHour = -1 })
			b.send(chatID, T.MdOff, nil)
			return
		}
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 23 {
			if err := b.st.Update(chatID, func(ch *state.Chat) { ch.DigestHour = n }); err != nil {
				b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
				return
			}
			b.send(chatID, fmt.Sprintf(T.MdSet, fmt.Sprintf("%02d:00", n), b.chatTZ(ctx, c)), nil)
		}
		return
	}
	// настройка вечернего напоминания
	if v, ok := strings.CutPrefix(cb.Data, "ev:"); ok {
		if _, ok2 := b.st.Get(chatID); !ok2 {
			b.send(chatID, T.NotLinked, nil)
			return
		}
		if v == "off" {
			_ = b.st.Update(chatID, func(ch *state.Chat) { ch.RateHour = -1 })
			b.send(chatID, T.EvOff, nil)
			return
		}
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 23 {
			if err := b.st.Update(chatID, func(ch *state.Chat) { ch.RateHour = n }); err != nil {
				b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
				return
			}
			b.send(chatID, fmt.Sprintf(T.EvSet, fmt.Sprintf("%02d:00", n)), nil)
		}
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
	case "setmd":
		if _, ok := b.st.Get(chatID); ok {
			b.send(chatID, T.SettingsPickDigest, mdPicker(T))
		} else {
			b.send(chatID, T.NotLinked, nil)
		}
	case "setev":
		if _, ok := b.st.Get(chatID); ok {
			b.send(chatID, T.SettingsPickEvening, evPicker(T))
		} else {
			b.send(chatID, T.NotLinked, nil)
		}
	case "rem:on":
		if _, ok2 := b.st.Get(chatID); !ok2 {
			b.send(chatID, T.NotLinked, nil)
			return
		}
		if err := b.st.Update(chatID, func(ch *state.Chat) {
			ch.DigestHour = defDigestHour
			ch.RateHour = defRateHour
			ch.RemOffered = true
		}); err != nil {
			b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
			return
		}
		b.send(chatID, T.RemOn, nil)
	case "rem:off":
		if _, ok2 := b.st.Get(chatID); !ok2 {
			b.send(chatID, T.NotLinked, nil)
			return
		}
		_ = b.st.Update(chatID, func(ch *state.Chat) { ch.RemOffered = true })
		b.send(chatID, T.RemOffAck, nil)
	}
}

// ---- настройки напоминаний ----

// onSettings — сводка напоминаний с inline-кнопками выбора.
func (b *Bot) onSettings(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	digestState := T.OffValue
	if c.DigestHour >= 0 {
		digestState = fmt.Sprintf("%02d:00", c.DigestHour)
	}
	rateState := T.OffValue
	if c.RateHour > 0 { // 0 в старых state-файлах = «выключено»
		rateState = fmt.Sprintf("%02d:00", c.RateHour)
	}
	msg := fmt.Sprintf(T.SettingsMsg, b.chatTZ(ctx, c), digestState, rateState)
	msg += "\n\n" + T.SettingsTZHint
	kb := tg.InlineKB([]tg.InlineButton{
		{Text: T.BtnSetDigest, Data: "setmd"},
		{Text: T.BtnSetEvening, Data: "setev"},
	})
	b.send(chatID, msg, kb)
}

// maybeRemOffer — легаси-чатам со всеми выключенными напоминаниями один раз
// предлагаем включить дайджест и вечернюю оценку (rem:on/rem:off). Дефолт
// «выключено» у регистраций старой версии молча не трогаем.
func (b *Bot) maybeRemOffer(chatID int64, T i18n.Msgs) {
	c, ok := b.st.Get(chatID)
	if !ok || c.RemOffered {
		return
	}
	if c.DigestHour >= 0 || c.RateHour > 0 {
		return // уже есть активные напоминания — не навязываем
	}
	// помечаем ДО отправки: оффер приходит ровно один раз
	if err := b.st.Update(chatID, func(ch *state.Chat) { ch.RemOffered = true }); err != nil {
		return
	}
	kb := tg.InlineKB([]tg.InlineButton{
		{Text: T.BtnRemOn, Data: "rem:on"},
		{Text: T.BtnRemOff, Data: "rem:off"},
	})
	b.send(chatID, T.RemOffer, kb)
}

// chatTZ — часовой пояс чата по профилю пользователя бэкенда.
func (b *Bot) chatTZ(ctx context.Context, c *state.Chat) string {
	u, err := b.client(c.ApiToken).GetUser(ctx, c.UserID)
	if err != nil {
		return "UTC"
	}
	return tzOrUTC(u.Timezone)
}

// mdPicker — инлайн-пикер часа утреннего дайджеста (3 в ряд).
func mdPicker(T i18n.Msgs) *tg.ReplyMarkup {
	var rows [][]tg.InlineButton
	for base := 6; base <= 11; base += 3 {
		var row []tg.InlineButton
		for h := base; h < base+3; h++ {
			row = append(row, tg.InlineButton{Text: fmt.Sprintf("%02d:00", h), Data: fmt.Sprintf("md:%d", h)})
		}
		rows = append(rows, row)
	}
	rows = append(rows, []tg.InlineButton{
		{Text: "12:00", Data: "md:12"},
		{Text: T.OffBtn, Data: "md:off"},
	})
	return tg.InlineKB(rows...)
}

// evPicker — инлайн-пикер часа вечернего напоминания (3 в ряд).
func evPicker(T i18n.Msgs) *tg.ReplyMarkup {
	var rows [][]tg.InlineButton
	for base := 18; base <= 21; base += 3 {
		var row []tg.InlineButton
		for h := base; h < base+3; h++ {
			row = append(row, tg.InlineButton{Text: fmt.Sprintf("%02d:00", h), Data: fmt.Sprintf("ev:%d", h)})
		}
		rows = append(rows, row)
	}
	rows = append(rows, []tg.InlineButton{
		{Text: "23:00", Data: "ev:23"},
		{Text: T.OffBtn, Data: "ev:off"},
	})
	return tg.InlineKB(rows...)
}

// ---- /conditions ----

// onConditions — rich-карточка дня: настроение, личный индекс, факторы.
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

	html := h + UnsafeRawTxt(tg.Italic(i18n.MoodLine(lang, cs.DayIndex.Score)))
	if !c.SeenIntro {
		html += tg.Paragraph(T.IndexIntro)
	}
	html += personalBlock(lang, T, cs)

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
	html += tg.Table(rows, tg.TableOpts{HeaderFirstRow: true, Striped: true, Bordered: true})

	// факторы: топ-3 с человеческими объяснениями + полный список в цитате
	if factors := cs.DayIndex.Factors; len(factors) > 0 {
		html += tg.Paragraph(T.InfluencesHdr)
		for _, f := range topFactors(factors, 3) {
			line := tg.Bold(i18n.FactorLabel(lang, f.Name))
			if e := i18n.FactorExplain(lang, f.Name); e != "" {
				line += " " + e
			}
			line += " " + deltaStr(f.Delta)
			html += UnsafeRawTxt(line)
		}
		var sb strings.Builder
		sb.WriteString(T.FactorsTitle + "\n")
		for _, f := range factors {
			fmt.Fprintf(&sb, "• %s: %s\n", i18n.FactorLabel(lang, f.Name), deltaStr(f.Delta))
		}
		html += tg.Blockquote(strings.TrimSuffix(sb.String(), "\n"), true)
	}
	html += tg.Paragraph(T.ConditionsClosing) + tg.Footer(T.ConditionsFoot)
	b.sendRich(chatID, html, nil)
	if !c.SeenIntro {
		_ = b.st.Update(chatID, func(ch *state.Chat) { ch.SeenIntro = true })
	}
}

// personalBlock — «Личный индекс» + пояснение (если бэкенд прислал блок personal).
func personalBlock(lang string, T i18n.Msgs, cs *api.Conditions) string {
	p := cs.Personal
	if p == nil {
		return ""
	}
	html := UnsafeRawTxt(tg.Bold(fmt.Sprintf(T.PersonalIdx, p.PersonalDayIndex)))
	if p.Delta != 0 {
		html += UnsafeRawTxt(tg.Italic(T.PersonalDeltaNote))
	} else {
		html += tg.Paragraph(T.PersonalZeroNote)
	}
	// личная ML-поправка: учтена всегда (в personal_day_index), объясняем —
	// как только модель набрала доверие, и честно говорим, что она учится.
	if p.MlConfidence != "" && p.MlConfidence != "none" && p.MlSamples >= 8 {
		html += tg.Paragraph(fmt.Sprintf(T.PersonalMlNote,
			deltaStr(p.MlDelta), p.MlSamples, mlConfWord(lang, p.MlConfidence)))
	} else if p.MlSamples > 0 && p.MlSamples < 8 {
		html += tg.Paragraph(fmt.Sprintf(T.PersonalMlWait, p.MlSamples))
	}
	return html
}

// mlConfWord — доверие модели по-человечески.
func mlConfWord(lang string, conf string) string {
	ru := lang == "ru"
	switch conf {
	case "high":
		if ru {
			return "высокое"
		}
		return "high"
	case "medium":
		if ru {
			return "среднее"
		}
		return "medium"
	default:
		if ru {
			return "низкое"
		}
		return "low"
	}
}

// topFactors — n факторов с наибольшим по модулю вкладом.
func topFactors(fs []api.IndexFactor, n int) []api.IndexFactor {
	out := make([]api.IndexFactor, len(fs))
	copy(out, fs)
	sort.SliceStable(out, func(i, j int) bool {
		return math.Abs(out[i].Delta) > math.Abs(out[j].Delta)
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// deltaStr — вклад фактора: «−4.4» (типографский минус) или «+1.2».
func deltaStr(v float64) string {
	if v < 0 {
		return fmt.Sprintf("−%.1f", -v)
	}
	return fmt.Sprintf("+%.1f", v)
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
	foot := UnsafeRawTxt(tg.Italic(fmt.Sprintf(T.ProfileFoot, p.Count)))
	b.sendRich(chatID, h+tg.ListOrdered(items, 1)+foot, nil)
}

// ---- /history (кнопка «📜 История») ----

// onHistory — последние 10 оценок (бэкенд отдаёт новые первыми).
func (b *Bot) onHistory(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	b.tg.SendChatAction(ctx, chatID, "typing")
	items, err := b.client(c.ApiToken).ListRatings(ctx, c.UserID)
	if err != nil {
		b.send(chatID, fmt.Sprintf(T.Failed, err), nil)
		return
	}
	if len(items) == 0 {
		b.send(chatID, T.HistoryEmpty, nil)
		return
	}
	if len(items) > 10 {
		items = items[:10]
	}
	h, _ := tg.Heading(2, T.HistoryHdr)
	var lines []string
	for _, r := range items {
		lines = append(lines, tg.UnsafeRaw(fmt.Sprintf("%s: %d", r.RatedOn, r.Value)))
	}
	b.sendRich(chatID, h+tg.ListBullet(lines), nil)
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
	b.sendRich(chatID, h+tg.Paragraph(ready(i18n.Norm(lang) == "ru")), mainMenu(lang))
}

// ---- /unlink ----

func (b *Bot) onUnlink(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	c, ok := b.st.Get(chatID)
	if !ok {
		b.send(chatID, T.NotLinked, nil)
		return
	}
	// Отзыв сессии — best effort: даже если сеть/бэкенд недоступны,
	// локальную привязку убираем.
	if c.ApiToken != "" {
		if err := b.client(c.ApiToken).RevokeTelegramSession(ctx, c.UserID); err != nil && !api.IsAuthRequired(err) {
			log.Printf("unlink: chat %d: revoke session: %v", chatID, err)
		}
	}
	_ = b.st.Delete(chatID)
	b.dropSess(chatID)
	b.clearAuthWarn(chatID)
	b.send(chatID, T.Unlinked, tg.RemoveKB())
}

// ---- /help ----

func (b *Bot) onHelp(ctx context.Context, chatID int64, lang string, T i18n.Msgs) {
	if _, ok := b.st.Get(chatID); ok {
		b.sendRich(chatID, helpRich(lang, T), mainMenu(lang))
		return
	}
	b.send(chatID, T.HelpHeader+"\n"+T.HelpBody, tg.RemoveKB())
}

// ---- планировщик напоминаний ----

// RunDigest — раз в минуту проверяет всем ли чатам пора послать
// утренний дайджест или вечернее напоминание об оценке.
func (b *Bot) RunDigest(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.safePass(ctx, "digestPass", b.digestPass)
			b.safePass(ctx, "ratePass", b.ratePass)
		}
	}
}

// safePass — гасит панику прохода планировщика: падение логируется,
// но минутный тикер продолжает работать.
func (b *Bot) safePass(ctx context.Context, name string, pass func(context.Context)) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("psp bot: scheduler %s panicked: %v", name, r)
		}
	}()
	pass(ctx)
}

// digestPass — утренний дайджест: индекс + настроение + топ-факторы.
func (b *Bot) digestPass(ctx context.Context) {
	for _, c := range b.st.All() {
		if c.DigestHour < 0 {
			continue
		}
		cl := b.client(c.ApiToken)
		// местное время чата берём из профиля пользователя бэкенда
		u, err := cl.GetUser(ctx, c.UserID)
		if err != nil {
			if api.IsAuthRequired(err) {
				b.warnAuthOnce(c.ChatID, "digestPass", err)
			} else {
				log.Printf("digestPass: chat %d: get user: %v", c.ChatID, err)
			}
			continue
		}
		loc, okLoc := b.loadLoc(c.ChatID, u.Timezone)
		if !okLoc {
			continue
		}
		now := b.now().In(loc)
		if now.Hour() < c.DigestHour {
			continue
		}
		today := now.Format("2006-01-02")
		if c.LastDigestOn == today {
			continue
		}
		T := i18n.Get(c.Locale)
		cs, err := cl.Conditions(ctx, c.UserID)
		if err != nil || cs.DayIndex == nil {
			if err != nil {
				if api.IsAuthRequired(err) {
					b.warnAuthOnce(c.ChatID, "digestPass", err)
				} else {
					log.Printf("digestPass: chat %d: conditions: %v (retry next tick)", c.ChatID, err)
				}
			}
			continue // попробуем на следующем тике
		}
		h, _ := tg.Heading(1, fmt.Sprintf(T.DigestMorningName, c.Name))
		html := h + tg.Paragraph(fmt.Sprintf(T.DigestIndex,
			cs.DayIndex.Score, i18n.MoodLine(c.Locale, cs.DayIndex.Score)))
		html += personalBlock(c.Locale, T, cs)
		if factors := cs.DayIndex.Factors; len(factors) > 0 {
			var labels []string
			for _, f := range topFactors(factors, 3) {
				labels = append(labels, i18n.FactorLabel(c.Locale, f.Name))
			}
			html += tg.Paragraph(fmt.Sprintf(T.DigestTop, strings.Join(labels, ", ")))
		}
		if !c.SeenIntro {
			html += tg.Paragraph(T.IndexIntro)
		}
		html += tg.Paragraph(T.DigestEvening)
		if err := b.sendRich(c.ChatID, html, nil); err != nil {
			log.Printf("digestPass: chat %d: send failed: %v (retry next tick)", c.ChatID, err)
			continue // день НЕ помечаем — повторим на следующем тике
		}
		_ = b.st.Update(c.ChatID, func(ch *state.Chat) {
			ch.LastDigestOn = today
			ch.SeenIntro = true
		})
	}
}

// ratePass — вечерняя проактивная оценка: один раз в день после RateHour.
// Если за сегодня оценка уже есть (из приложения, веба или бота) —
// напоминание не шлём, день считаем закрытым.
func (b *Bot) ratePass(ctx context.Context) {
	for _, c := range b.st.All() {
		h := c.RateHour
		if h <= 0 { // 0 в старых state-файлах = «выключено»
			continue
		}
		cl := b.client(c.ApiToken)
		u, err := cl.GetUser(ctx, c.UserID)
		if err != nil {
			if api.IsAuthRequired(err) {
				b.warnAuthOnce(c.ChatID, "ratePass", err)
			} else {
				log.Printf("ratePass: chat %d: get user: %v", c.ChatID, err)
			}
			continue
		}
		loc, okLoc := b.loadLoc(c.ChatID, u.Timezone)
		if !okLoc {
			continue
		}
		now := b.now().In(loc)
		if now.Hour() < h {
			continue
		}
		today := now.Format("2006-01-02")
		if c.LastRateOn == today {
			continue
		}
		items, err := cl.ListRatings(ctx, c.UserID)
		if err != nil {
			if api.IsAuthRequired(err) {
				b.warnAuthOnce(c.ChatID, "ratePass", err)
			} else {
				log.Printf("ratePass: chat %d: list ratings: %v (retry next tick)", c.ChatID, err)
			}
			continue // не помечаем день — повторим на следующем тике
		}
		if ratedForDay(items, today) {
			// оценка уже стоит (например, из приложения) — не напоминаем
			_ = b.st.Update(c.ChatID, func(ch *state.Chat) { ch.LastRateOn = today })
			continue
		}
		T := i18n.Get(c.Locale)
		if err := b.send(c.ChatID, fmt.Sprintf(T.RatePrompt, c.Name), qrateKB(T)); err != nil {
			log.Printf("ratePass: chat %d: send failed: %v (retry next tick)", c.ChatID, err)
			continue // день НЕ помечаем — повторим на следующем тике
		}
		// помечаем день только после успешной отправки
		_ = b.st.Update(c.ChatID, func(ch *state.Chat) { ch.LastRateOn = today })
	}
}

// ratedForDay — есть ли среди оценок оценка на целевой местный день
// (rated_for, для старых записей — rated_on).
func ratedForDay(items []api.Rating, day string) bool {
	for _, r := range items {
		d := strings.TrimSpace(r.RatedFor)
		if d == "" {
			d = strings.TrimSpace(r.RatedOn)
		}
		if len(d) > 10 {
			d = d[:10]
		}
		if d == day {
			return true
		}
	}
	return false
}

func tzOrUTC(tz string) string {
	if tz == "" || tz == "auto" {
		return "UTC"
	}
	return tz
}

// loadLoc — таймзона чата с однократным логом ошибки: молчаливый continue
// при битой зоне был первопричиной «напоминания не приходят» на проде
// (alpine-контейнер без tzdata); теперь база зон встроена в бинарник,
// а остаточная ошибка видна в логе один раз на чат, не каждый тик.
func (b *Bot) loadLoc(chatID int64, tz string) (*time.Location, bool) {
	loc, err := b.loadTZ(tzOrUTC(tz))
	if err == nil {
		return loc, true
	}
	b.mu.Lock()
	warned := b.tzWarned[chatID]
	if !warned {
		b.tzWarned[chatID] = true
	}
	b.mu.Unlock()
	if !warned {
		log.Printf("psp bot: chat %d: cannot load timezone %q: %v — reminders stalled", chatID, tz, err)
	}
	return nil, false
}
