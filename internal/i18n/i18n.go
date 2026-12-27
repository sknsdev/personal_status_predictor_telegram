// Package i18n — тексты бота на двух языках.
package i18n

import "strings"

func Norm(lang string) string {
	switch strings.ToLower(strings.SplitN(lang, "-", 2)[0]) {
	case "ru", "uk", "be", "kk":
		return "ru"
	default:
		return "en"
	}
}

type Msgs struct {
	WelcomeLinked  string
	WelcomeNew     string // rich: заголовок+абзацы+список, заканчивается AskName
	AskName        string
	AskLocation    string
	Linked         string // %s=timezone, %s=token
	HelpHeader     string
	HelpBody       string
	NotLinked      string
	NotLinkedMenu  string // кнопка меню от незнакомого юзера
	AskRating      string
	Rated          string // %d
	RatedOn        string // %s
	RatedThanks    string // rich: %d — номер оценки
	ConditionsHdr  string // %s score (уже с эмодзи)
	NoConditions   string
	ForecastHdr    string // %s date
	ForecastBody   string // %d value, %s conf, %s method, %.0f–%.0f range
	ForecastHow    string // %d samples
	ComingTomorrow string // %d оценок
	HoroscopeHdr   string // %s sign, %s date
	HoroscopeFoot  string
	ProfileHdr     string
	ProfileLow     string
	ProfileFoot    string // %d samples
	ExportCaption  string
	Unlinked       string
	AlreadyLinked  string
	LinkUsage      string
	LinkInvalid    string // неверный/истёкший код привязки
	LinkSuccessHdr string // заголовок успешной привязки
	LinkSuccess    string // %s имя аккаунта
	AskBirthDate   string
	BirthSaved     string // %s sign
	BirthInvalid   string
	Failed         string
	RateValue      string
	ConditionsFoot string
	FactorsTitle   string
	Motivators     [3]string

	// ---- постоянное reply-меню ----
	BtnNow       string
	BtnRate      string
	BtnForecast  string
	BtnHoroscope string
	BtnProfile   string
	BtnMore      string
	BtnHistory   string
	BtnExport    string
	BtnSettings  string
	BtnHelp      string
	BtnBack      string
	MorePanel    string

	// ---- история оценок ----
	HistoryHdr   string
	HistoryEmpty string

	// ---- настройки напоминаний ----
	SettingsMsg         string // %s tz, %s digest, %s rate
	OffValue            string // «выкл» в сводке настроек
	OffBtn              string // кнопка «Выключить» в пикерах
	BtnSetDigest        string // callback setmd
	BtnSetEvening       string // callback setev
	SettingsPickDigest  string
	SettingsPickEvening string
	MdSet               string // %s ЧЧ:ММ, %s tz
	EvSet               string // %s ЧЧ:ММ
	MdOff               string
	EvOff               string

	// ---- вечерняя проактивная оценка ----
	RatePrompt     string // %s name
	QrateGreat     string // %d
	QrateGood      string // %d
	QrateSoSo      string // %d
	QrateBad       string // %d
	QrateCustom    string // кнопка «Оценить точнее»
	QrateCustomAsk string
	QrateSkipped   string
	QrateThanks90  string // %d
	QrateThanks75  string // %d
	QrateThanks50  string // %d
	QrateThanks30  string // %d

	// ---- человеческий индекс / дайджест ----
	IndexIntro        string
	PersonalIdx       string // %.0f
	PersonalDeltaNote string
	PersonalZeroNote  string
	PersonalMlNote    string // %s signed ml_delta, %d samples, %s confidence
	PersonalMlWait    string // %d — сколько дней оценок не хватает до 8
	InfluencesHdr     string
	ConditionsClosing string
	DigestMorningName string // %s name
	DigestIndex       string // %.0f score, %s mood
	DigestTop         string // %s joined factor labels
	DigestEvening     string

	// ---- напоминания: дефолты и легаси-оффер ----
	RemindersDefault string // абзац о дефолтных напоминаниях в подтверждении регистрации
	SettingsTZHint   string // нижняя строка-подсказка в «⚙️ Настройки»
	RemOffer         string // легаси-оффер включения напоминаний
	BtnRemOn         string // callback rem:on
	BtnRemOff        string // callback rem:off
	RemOn            string // подтверждение после rem:on
	RemOffAck        string // ответ после rem:off
}

var cat = map[string]Msgs{
	"en": {
		WelcomeLinked: "Welcome back, %s! Your environment snapshot is one tap away.",
		WelcomeNew:    "STATUS PREDICTOR",
		AskName:       "What's your name? 😊",
		AskLocation:   "Nice to meet you, %s! 🤝 Now send me your location — I need it for accurate weather and pressure data 📍",
		Linked:        "PROFILE CREATED",
		HelpHeader:    "What I can do 🧠",
		HelpBody: "/conditions — day quality right now\n" +
			"/rate — rate how you feel (e.g., /rate 75)\n" +
			"/forecast — tomorrow's forecast\n" +
			"/horoscope — your horoscope\n" +
			"/profile — your profile and data\n" +
			"/export — export your ratings\n" +
			"/setbirthdate — set your birth date\n" +
			"/digest — reminder settings\n" +
			"/link CODE — link an existing PSP account (code in app Settings)\n" +
			"/unlink — unlink account from this chat\n" +
			"/help — this help",
		NotLinked:      "We haven't met yet 🙈 Hit /start — and let's begin!",
		NotLinkedMenu:  "We haven't met yet 🙂 Tap /start and answer a couple of quick questions — then I'll show your index, forecast and horoscope. Takes about a minute.",
		AskRating:      "How do you feel right now? 🤔",
		Rated:          "Saved: %d/100 ✅",
		RatedOn:        "Date: %s",
		RatedThanks:    "That's rating #%d — the model grows smarter with every one.",
		ConditionsHdr:  "Day quality: %.1f/100 ✨",
		NoConditions:   "Could not fetch conditions right now, try later.",
		ForecastHdr:    "Tomorrow, %s 🔮",
		ForecastBody:   "Predicted well-being: %.0f (%s, %s) · range %.0f–%.0f",
		ForecastHow:    "The forecast is built by ridge regression over 15 features (weather, air, astro). Your ratings in training so far: %d.",
		ComingTomorrow: "The forecast gets personal after %d+ ratings 😉",
		HoroscopeHdr:   "%s — today",
		HoroscopeFoot:  "freehoroscopeapi.com · cross-check with your astro data in /conditions",
		ProfileHdr:     "Your personal triggers",
		ProfileLow:     "Not enough ratings yet — need at least 5 days. Keep rating!",
		ProfileFoot:    "over 15 features · %d ratings in training",
		ExportCaption:  "Your data export (JSON).",
		Unlinked:       "Forgotten. Press /start to register again.",
		AlreadyLinked:  "You're already linked as user #%d. /unlink first to re-register.",
		LinkUsage:      "Send the link code from the PSP app: /link CODE",
		LinkInvalid:    "The link code is invalid or expired. Get a fresh code in the PSP app: Settings → Link Telegram.",
		LinkSuccessHdr: "ACCOUNT LINKED",
		LinkSuccess:    "%s, your PSP account is linked. Ratings made in the app and in this bot are shared — your forecast learns from all of them.",
		AskBirthDate:   "Want a horoscope and astro-signs? ✨ Send your birth date as YYYY-MM-DD — or hit Skip",
		BirthSaved:     "Got it! ☀️ Sun in %s — astrology is now part of your profile ✨",
		BirthInvalid:   "Unrecognized date. Format: YYYY-MM-DD, e.g., 1990-08-01.",
		Failed:         "Backend error: %s. Try again later.",
		RateValue:      "Please rate 0–100, e.g., /rate 75.",
		ConditionsFoot: "Data: Open-Meteo · NOAA · Roshydromet GMI",
		FactorsTitle:   "What lowers the index 📉",
		Motivators: [3]string{
			"Every rating makes your forecast sharper 🎯",
			"You just gave your future self a little more clarity 🔮",
			"A small step today — a smarter forecast tomorrow 💫",
		},

		// постоянное reply-меню
		BtnNow:       "☀️ Now",
		BtnRate:      "⭐ Rate",
		BtnForecast:  "🔮 Forecast",
		BtnHoroscope: "🔭 Horoscope",
		BtnProfile:   "👤 Profile",
		BtnMore:      "☰ More",
		BtnHistory:   "📜 History",
		BtnExport:    "📤 Export",
		BtnSettings:  "⚙️ Settings",
		BtnHelp:      "❓ Help",
		BtnBack:      "⬅️ Back",
		MorePanel:    "Here are a few more things 👇",

		// история
		HistoryHdr:   "📜 Rating history",
		HistoryEmpty: "No ratings yet. Tap \"Rate\" in the menu to add your first.",

		// настройки напоминаний
		SettingsMsg:         "⚙️ Reminder settings\n\nTime zone: %s — detected automatically from your profile.\n\nMorning digest: %s\nEvening rating: %s\n\nChoose what to change:",
		OffValue:            "off",
		OffBtn:              "Off",
		BtnSetDigest:        "☀️ Digest",
		BtnSetEvening:       "🌙 Evening rating",
		SettingsPickDigest:  "Choose the morning digest time:",
		SettingsPickEvening: "Choose the evening reminder time:",
		MdSet:               "Done ✅ I'll send the morning digest at %s (%s).",
		EvSet:               "Done ✅ This evening at %s I'll remind you to rate your day.",
		MdOff:               "Morning digest is off ⏸ You can turn it back on here, in \"Settings\".",
		EvOff:               "Evening reminder is off ⏸ You can rate your day any time — the \"Rate\" button.",

		// вечерняя оценка
		RatePrompt:     "Good evening, %s 🌙 How was your day? Rate how you feel:",
		QrateGreat:     "Great · %d",
		QrateGood:      "Good · %d",
		QrateSoSo:      "So-so · %d",
		QrateBad:       "Bad · %d",
		QrateCustom:    "Rate precisely",
		QrateCustomAsk: "Send a number from 0 to 100 — how good did you feel today.",
		QrateSkipped:   "Got it — no rating today 🌙 If you change your mind, the \"Rate\" button is always in the menu.",
		QrateThanks90:  "Thanks, saved: %d 💚 Note down what made the day good — it helps me learn your strong days.",
		QrateThanks75:  "Thanks, saved: %d 💚 A short evening walk will lock this state in.",
		QrateThanks50:  "Thanks, saved: %d 💚 Your body needs water and some screen-free rest today.",
		QrateThanks30:  "Thanks, saved: %d 🧡 Be gentle with yourself: warm tea and an early night — tomorrow may feel lighter.",

		// человеческий индекс / дайджест
		IndexIntro:        "The index is a simple \"day-friendliness\" score for how you feel: weather, air and even space weather are folded into one number from 0 to 100. The higher it is, the more reason to expect an easy day; the lower it is, the more gently you should treat yourself. It's not a verdict — just a heads-up for days that will ask more of you.",
		PersonalIdx:       "Personal index: %.0f",
		PersonalDeltaNote: "It factors in your birth date — how today's sky interacts with your natal Sun and Moon — so in the same city it differs from person to person.",
		PersonalZeroNote:  "The stars add no personal corrections today — your personal index matches the common one.",
		PersonalMlNote:    "Plus your personal ML correction %s — how you personally react to deviations from your own weather norms (learned from %d rated days, confidence %s).",
		PersonalMlWait:    "Your personal weather model is still learning: rated days %d/8 — rate your days and it will start adjusting the index to your reactions.",
		InfluencesHdr:     "What's shaping today's index:",
		ConditionsClosing: "The higher the index, the easier your day should feel.",
		DigestMorningName: "Good morning, %s! ☀️",
		DigestIndex:       "Day quality index: %.0f/100 — %s.",
		DigestTop:         "It's mostly shaped by: %s.",
		DigestEvening:     "Have an easy day — I'll stop by this evening for your rating 🌙",

		// напоминания: дефолты и легаси-оффер
		RemindersDefault: "Every morning at 8:00 — your day digest; every evening at 21:00 — I'll ask how you feel. Change it: ⚙️ Settings.",
		SettingsTZHint:   "Reminders arrive in your local time.",
		RemOffer:         "New: reminders — a morning digest and an evening rating. Turn them on?",
		BtnRemOn:         "Enable (8:00/21:00)",
		BtnRemOff:        "No thanks",
		RemOn:            "Done ✅ Every morning at 8:00 — your day digest; every evening at 21:00 — I'll ask how you feel. Change it: ⚙️ Settings.",
		RemOffAck:        "OK, no reminders then. You can turn them on any time in ⚙️ Settings.",
	},
	"ru": {
		WelcomeLinked: "С возвращением, %s! Снимок среды — в one tap.",
		WelcomeNew:    "ПРЕДСКАЗАТЕЛЬ СОСТОЯНИЯ",
		AskName:       "Как тебя зовут? 😊",
		AskLocation:   "Приятно познакомиться, %s! 🤝 Теперь отправь мне свою геопозицию — она нужна для точных данных о погоде и давлении 📍",
		Linked:        "ПРОФИЛЬ СОЗДАН",
		HelpHeader:    "Что я умею 🧠",
		HelpBody: "/conditions — качество дня прямо сейчас\n" +
			"/rate — оценить самочувствие (например, /rate 75)\n" +
			"/forecast — прогноз на завтра\n" +
			"/horoscope — твой гороскоп\n" +
			"/profile — твой профиль и данные\n" +
			"/export — выгрузить свои оценки\n" +
			"/setbirthdate — указать дату рождения\n" +
			"/digest — настройки напоминаний\n" +
			"/link КОД — привязать существующий аккаунт PSP (код в настройках приложения)\n" +
			"/unlink — отвязать аккаунт от этого чата\n" +
			"/help — эта справка",
		NotLinked:      "Мы ещё не знакомы 🙈 Нажми /start — и начнём!",
		NotLinkedMenu:  "Мы ещё не знакомы 🙂 Чтобы я показал индекс, прогноз и гороскоп, нажмите /start и ответьте на пару коротких вопросов — это займёт минуту.",
		AskRating:      "Как себя чувствуешь прямо сейчас? 🤔",
		Rated:          "Сохранено: %d/100 ✅",
		RatedOn:        "День: %s",
		RatedThanks:    "Это уже %d-я оценка — модель становится умнее с каждой.",
		ConditionsHdr:  "Качество дня: %.1f/100 ✨",
		NoConditions:   "Не удалось получить данные о среде, попробуй позже.",
		ForecastHdr:    "Завтра, %s 🔮",
		ForecastBody:   "Прогноз самочувствия: %.0f (%s, %s) · диапазон %.0f–%.0f",
		ForecastHow:    "Прогноз строится ridge-регрессией по 15 признакам (погода, воздух, астро). Твоих оценок в обучении пока: %d.",
		ComingTomorrow: "Прогноз станет личным после %d+ оценок 😉",
		HoroscopeHdr:   "%s — сегодня",
		HoroscopeFoot:  "freehoroscopeapi.com · сверка с твоими астро-данными в /conditions",
		ProfileHdr:     "Твои личные триггеры",
		ProfileLow:     "Оценок пока мало — нужно минимум 5 дней. Продолжай оценивать!",
		ProfileFoot:    "по 15 признакам · %d оценок в обучении",
		ExportCaption:  "Экспорт твоих данных (JSON).",
		Unlinked:       "Забыли. Нажми /start для новой регистрации.",
		AlreadyLinked:  "Ты уже привязан как пользователь #%d. Сначала /unlink.",
		LinkUsage:      "Отправьте код привязки из приложения PSP: /link КОД",
		LinkInvalid:    "Код привязки неверный или истёк. Получите новый код в приложении PSP: Настройки → Привязать Telegram.",
		LinkSuccessHdr: "АККАУНТ ПРИВЯЗАН",
		LinkSuccess:    "%s, ваш аккаунт PSP привязан. Оценки из приложения и из этого бота общие — прогноз учится на всех.",
		AskBirthDate:   "Хочешь гороскоп и астро-признаки? ✨ Отправь дату рождения в формате ГГГГ-ММ-ДД — или нажми Skip",
		BirthSaved:     "Записал! ☀️ Солнце в знаке %s — теперь в твоём профиле есть астрология ✨",
		BirthInvalid:   "Не понял дату. Формат: ГГГГ-ММ-ДД, например 1990-08-01.",
		Failed:         "Ошибка бэкенда: %s. Попробуй позже.",
		RateValue:      "Оцени от 0 до 100, например /rate 75.",
		ConditionsFoot: "Данные: Open-Meteo · NOAA · ИПГ Росгидромет",
		FactorsTitle:   "Что снижает индекс 📉",
		Motivators: [3]string{
			"Каждая оценка делает прогноз точнее 🎯",
			"Ты только что подарил будущему себе чуть больше ясности 🔮",
			"Маленький шаг сегодня — умный прогноз завтра 💫",
		},

		// постоянное reply-меню
		BtnNow:       "☀️ Сейчас",
		BtnRate:      "⭐ Оценить",
		BtnForecast:  "🔮 Прогноз",
		BtnHoroscope: "🔭 Гороскоп",
		BtnProfile:   "👤 Профиль",
		BtnMore:      "☰ Ещё",
		BtnHistory:   "📜 История",
		BtnExport:    "📤 Экспорт",
		BtnSettings:  "⚙️ Настройки",
		BtnHelp:      "❓ Помощь",
		BtnBack:      "⬅️ Назад",
		MorePanel:    "Вот ещё несколько возможностей 👇",

		// история
		HistoryHdr:   "📜 История оценок",
		HistoryEmpty: "Оценок пока нет. Нажмите «Оценить» в меню, чтобы поставить первую.",

		// настройки напоминаний
		SettingsMsg:         "⚙️ Настройки напоминаний\n\nЧасовой пояс: %s — определил автоматически по вашему профилю.\n\nУтренний дайджест: %s\nВечерняя оценка: %s\n\nВыберите, что хотите изменить:",
		OffValue:            "выкл",
		OffBtn:              "Выключить",
		BtnSetDigest:        "☀️ Дайджест",
		BtnSetEvening:       "🌙 Вечерняя оценка",
		SettingsPickDigest:  "Выберите время утреннего дайджеста:",
		SettingsPickEvening: "Выберите время вечернего напоминания:",
		MdSet:               "Готово ✅ Утренний дайджест буду присылать в %s (%s).",
		EvSet:               "Готово ✅ Вечером, в %s, напомню поставить оценку дню.",
		MdOff:               "Утренний дайджест выключен ⏸ Включить снова можно здесь же, в «Настройках».",
		EvOff:               "Вечернее напоминание выключено ⏸ Оценить день можно в любой момент — кнопка «Оценить».",

		// вечерняя оценка
		RatePrompt:     "Добрый вечер, %s 🌙 Как прошёл день? Оцените самочувствие:",
		QrateGreat:     "Отлично · %d",
		QrateGood:      "Хорошо · %d",
		QrateSoSo:      "Так себе · %d",
		QrateBad:       "Плохо · %d",
		QrateCustom:    "Оценить точнее",
		QrateCustomAsk: "Напишите число от 0 до 100 — насколько хорошим было самочувствие сегодня.",
		QrateSkipped:   "Понял, без оценки сегодня 🌙 Если передумаете — кнопка «Оценить» всегда в меню.",
		QrateThanks90:  "Спасибо, записал: %d 💚 Запишите, что день сделал таким хорошим — так я лучше узнаю ваши сильные дни.",
		QrateThanks75:  "Спасибо, записал: %d 💚 Короткая вечерняя прогулка закрепит это состояние.",
		QrateThanks50:  "Спасибо, записал: %d 💚 Сегодня организму нужны вода и отдых без экранов.",
		QrateThanks30:  "Спасибо, записал: %d 🧡 Будьте мягче к себе: тёплый чай и ранний сон — завтра может быть легче.",

		// человеческий индекс / дайджест
		IndexIntro:        "Индекс — это простая оценка «дружелюбности» дня для вашего самочувствия: погода, воздух и даже космическая обстановка сложены в одно число от 0 до 100. Чем оно выше, тем больше поводов ждать лёгкого дня; чем ниже — тем внимательнее стоит быть к себе. Это не приговор, а подсказка, когда день попросит больше заботы.",
		PersonalIdx:       "Личный индекс: %.0f",
		PersonalDeltaNote: "Он учитывает вашу дату рождения — как сегодняшний небесный «прогноз» складывается с вашим натальным Солнцем и Луной, — поэтому в одном городе у разных людей он свой.",
		PersonalZeroNote:  "Сегодня звёзды не добавляют персональных поправок — ваш личный индекс совпадает с общим.",
		PersonalMlNote:    "Плюс ваша личная ML-поправка %s — как именно вы реагируете на отклонения погоды от ваших собственных норм (выучено по %d оценённым дням, доверие %s).",
		PersonalMlWait:    "Ваша личная погодная модель ещё учится: оценённых дней %d/8 — оценивайте дни, и индекс начнёт подстраиваться под ваши реакции.",
		InfluencesHdr:     "Что сегодня влияет на индекс:",
		ConditionsClosing: "Чем выше индекс — тем легче должен быть день.",
		DigestMorningName: "Доброе утро, %s! ☀️",
		DigestIndex:       "Индекс качества дня: %.0f/100 — %s.",
		DigestTop:         "Больше всего сегодня влияют: %s.",
		DigestEvening:     "Пусть день будет лёгким — вечером загляну за вашей оценкой 🌙",

		// напоминания: дефолты и легаси-оффер
		RemindersDefault: "Каждое утро в 8:00 — сводка дня, вечером в 21:00 — спрошу самочувствие. Изменить: ⚙️ Настройки.",
		SettingsTZHint:   "Напоминания приходят в ваше местное время.",
		RemOffer:         "Появились напоминания: утренний дайджест и вечерняя оценка. Включить?",
		BtnRemOn:         "Включить (8:00/21:00)",
		BtnRemOff:        "Не надо",
		RemOn:            "Готово ✅ Каждое утро в 8:00 — сводка дня, вечером в 21:00 — спрошу самочувствие. Изменить: ⚙️ Настройки.",
		RemOffAck:        "Хорошо, напоминать не буду. Включить можно в любой момент: ⚙️ Настройки.",
	},
}

func Get(lang string) Msgs { return cat[Norm(lang)] }

// MoodLine — человеческая строка про день по индексу качества.
func MoodLine(lang string, score float64) string {
	ru := Norm(lang) == "ru"
	switch {
	case score >= 90:
		if ru {
			return "Отличный день — живи на полную!"
		}
		return "A great day — live it fully!"
	case score >= 75:
		if ru {
			return "Хороший день, всё идёт своим чередом."
		}
		return "A good day, everything on track."
	case score >= 60:
		if ru {
			return "Ровный день, без сюрпризов."
		}
		return "An even, steady day."
	case score >= 45:
		if ru {
			return "День так себе — поберегите силы."
		}
		return "So-so day — take it easy."
	case score >= 30:
		if ru {
			return "Тяжёлый день — сбавьте обороты."
		}
		return "A heavy day — slow down."
	default:
		if ru {
			return "Очень трудный день — берегите себя."
		}
		return "A rough day — self-care first."
	}
}

// FactorLabel — подписи факторов индекса (id из бэкенда).
var factors = map[string]map[string]string{
	"en": {
		"pressure_deviation": "pressure deviation", "pressure_trend": "pressure jumps",
		"cold": "cold", "heat": "heat", "dry_air": "dry air", "humid_air": "humid air",
		"wind": "wind", "uv": "UV", "short_daylight": "short day",
		"precipitation": "precipitation", "air_quality": "air quality", "pm2_5": "PM2.5",
		"pollen": "pollen", "geomagnetic_kp": "geomagnetic storm", "solar_xray": "solar flare",
		"seismic": "seismic activity", "smoke": "smoke from fires",
	},
	"ru": {
		"pressure_deviation": "отклонение давления", "pressure_trend": "скачки давления",
		"cold": "холод", "heat": "жара", "dry_air": "сухой воздух", "humid_air": "влажный воздух",
		"wind": "ветер", "uv": "УФ", "short_daylight": "короткий день",
		"precipitation": "осадки", "air_quality": "качество воздуха", "pm2_5": "PM2.5",
		"pollen": "пыльца", "geomagnetic_kp": "магнитная буря", "solar_xray": "вспышка на Солнце",
		"seismic": "сейсмическая активность", "smoke": "дым от пожаров",
	},
}

func FactorLabel(lang, id string) string {
	if m, ok := factors[Norm(lang)]; ok {
		if l, ok := m[id]; ok {
			return l
		}
	}
	return id
}

// FactorExplain — человеческое объяснение фактора (одно предложение,
// без порогов и жаргона); "" для неизвестного id.
var factorExplain = map[string]map[string]string{
	"en": {
		"pressure_deviation": "Pressure is far from what you're used to — headache and sluggishness are possible.",
		"pressure_trend":     "Pressure is changing fast — your body needs time to adjust, may feel drowsy.",
		"cold":               "Bitter cold: your body burns energy staying warm — fatigue arrives sooner.",
		"heat":               "Heat strains the heart — weakness and irritability are possible.",
		"dry_air":            "The air is dry — eyes and throat get parched, focus slips away.",
		"humid_air":          "Muggy humidity — breathing feels heavier, tiredness builds faster.",
		"wind":               "Strong wind is tiring and adds a layer of edginess.",
		"uv":                 "The sun is intense — protect your skin and eyes.",
		"short_daylight":     "Daylight is scarce — lack of light breeds sleepiness and low mood.",
		"precipitation":      "Rain or snow — damp chill that invites sleepiness and dims the mood.",
		"air_quality":        "The air is polluted — you tire faster, go easier on deep breaths outdoors.",
		"pm2_5":              "Fine dust in the air reaches deep into the lungs — better to shorten walks.",
		"pollen":             "Pollen is in the air — allergies may bring a runny nose and watery eyes.",
		"geomagnetic_kp":     "Earth's magnetic field is restless — weather-sensitive people feel worse.",
		"solar_xray":         "A solar flare stirs the magnetic field — insomnia and anxiety are possible.",
		"seismic":            "There was seismic activity nearby — background unease may creep up.",
		"smoke":              "Smoke from fires is in the air — keep windows closed and cut walks short.",
	},
	"ru": {
		"pressure_deviation": "Давление сильно отличается от привычного — возможны головная боль и вялость.",
		"pressure_trend":     "Давление быстро меняется — организму нужно время перестроиться, может тянуть в сон.",
		"cold":               "Сильный холод: тело тратит силы на обогрев — быстрее приходит усталость.",
		"heat":               "Жара даёт нагрузку на сердце — возможны слабость и раздражительность.",
		"dry_air":            "Воздух сухой — сохнут глаза и горло, труднее сосредоточиться.",
		"humid_air":          "Влажная духота — дышится тяжелее, усталость накапливается быстрее.",
		"wind":               "Сильный ветер утомляет и добавляет нервозности.",
		"uv":                 "Солнце очень активно — берегите кожу и глаза.",
		"short_daylight":     "Световой день короткий — не хватает света, накапливаются сонливость и тоска.",
		"precipitation":      "Дождь или снег — промозглая сырость, тянет в сон и портит настроение.",
		"air_quality":        "Воздух загрязнён — легче устаёшь, дышать стоит аккуратнее.",
		"pm2_5":              "В воздухе мелкая пыль, глубоко проходящая в лёгкие — прогулки лучше сократить.",
		"pollen":             "Пыльца в воздухе — при аллергии возможны насморк и слезящиеся глаза.",
		"geomagnetic_kp":     "Магнитное поле Земли возмущено — метеочувствительным тяжелее обычного.",
		"solar_xray":         "Солнечная вспышка будоражит магнитное поле — возможны бессонница и тревожность.",
		"seismic":            "Поблизости была сейсмическая активность — фоновая тревожность может подрасти.",
		"smoke":              "В воздухе дым от пожаров — лучше закрыть окна и сократить прогулки.",
	},
}

func FactorExplain(lang, id string) string {
	if m, ok := factorExplain[Norm(lang)]; ok {
		return m[id]
	}
	return ""
}

// PhaseLabel — фазы Луны.
var phases = map[string]map[string]string{
	"en": {
		"new": "new moon", "waxing_crescent": "waxing crescent", "first_quarter": "first quarter",
		"waxing_gibbous": "waxing gibbous", "full": "full moon", "waning_gibbous": "waning gibbous",
		"last_quarter": "last quarter", "waning_crescent": "waning crescent",
	},
	"ru": {
		"new": "новолуние", "waxing_crescent": "растущий серп", "first_quarter": "первая четверть",
		"waxing_gibbous": "растущая Луна", "full": "полнолуние", "waning_gibbous": "убывающая Луна",
		"last_quarter": "последняя четверть", "waning_crescent": "убывающий серп",
	},
}

func PhaseLabel(lang, id string) string {
	if m, ok := phases[Norm(lang)]; ok {
		if l, ok := m[id]; ok {
			return l
		}
	}
	return id
}

// ConfidenceLabel.
func ConfidenceLabel(lang, c string) string {
	ru := Norm(lang) == "ru"
	switch c {
	case "high":
		if ru {
			return "высокая точность"
		}
		return "high confidence"
	case "medium":
		if ru {
			return "средняя точность"
		}
		return "medium confidence"
	case "low":
		if ru {
			return "низкая точность"
		}
		return "low confidence"
	default:
		if ru {
			return "очень низкая точность"
		}
		return "very low confidence"
	}
}

// SignEmoji — «♑ Козерог»/«♑ Capricorn» по имени знака (lowercase).
func SignEmoji(lang, sign string) string {
	ru := Norm(lang) == "ru"
	s := strings.ToLower(strings.TrimSpace(sign))
	var emoji, title string
	switch s {
	case "aries":
		emoji, title = "♈", "Aries"
	case "taurus":
		emoji, title = "♉", "Taurus"
	case "gemini":
		emoji, title = "♊", "Gemini"
	case "cancer":
		emoji, title = "♋", "Cancer"
	case "leo":
		emoji, title = "♌", "Leo"
	case "virgo":
		emoji, title = "♍", "Virgo"
	case "libra":
		emoji, title = "♎", "Libra"
	case "scorpio":
		emoji, title = "♏", "Scorpio"
	case "sagittarius":
		emoji, title = "♐", "Sagittarius"
	case "capricorn":
		emoji, title = "♑", "Capricorn"
	case "aquarius":
		emoji, title = "♒", "Aquarius"
	case "pisces":
		emoji, title = "♓", "Pisces"
	default:
		return sign
	}
	if ru {
		switch s {
		case "aries":
			title = "Овен"
		case "taurus":
			title = "Телец"
		case "gemini":
			title = "Близнецы"
		case "cancer":
			title = "Рак"
		case "leo":
			title = "Лев"
		case "virgo":
			title = "Дева"
		case "libra":
			title = "Весы"
		case "scorpio":
			title = "Скорпион"
		case "sagittarius":
			title = "Стрелец"
		case "capricorn":
			title = "Козерог"
		case "aquarius":
			title = "Водолей"
		case "pisces":
			title = "Рыбы"
		}
	}
	return emoji + " " + title
}
