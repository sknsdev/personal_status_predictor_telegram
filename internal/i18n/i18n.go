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
	AskBirthDate   string
	BirthSaved     string // %s sign
	BirthInvalid   string
	DigestMorning  string // %s name, %d score
	DigestPrompt   string
	DigestFoot     string
	SetDigest      string // %s state
	Failed         string
	RateValue      string
	ConditionsFoot string
	FactorsTitle   string
	MenuConditions string
	MenuRate       string
	MenuForecast   string
	Motivators     [3]string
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
			"/digest — morning digest\n" +
			"/unlink — unlink location and delete profile\n" +
			"/help — this help",
		NotLinked:      "We haven't met yet 🙈 Hit /start — and let's begin!",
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
		AskBirthDate:   "Want a horoscope and astro-signs? ✨ Send your birth date as YYYY-MM-DD — or hit Skip",
		BirthSaved:     "Got it! ☀️ Sun in %s — astrology is now part of your profile ✨",
		BirthInvalid:   "Unrecognized date. Format: YYYY-MM-DD, e.g., 1990-08-01.",
		DigestMorning:  "Good morning, %s! ☀️ Today's day quality: %.1f/100",
		DigestPrompt:   "How did you feel yesterday? Rate it in one command: /rate 75 👆",
		DigestFoot:     "Morning digest. Turn off: /digest off",
		SetDigest:      "Morning digest: %s. Set the hour with /digest 8 (0–23) or /digest off.",
		Failed:         "Backend error: %s. Try again later.",
		RateValue:      "Please rate 0–100, e.g., /rate 75.",
		ConditionsFoot: "Data: Open-Meteo · NOAA · Roshydromet GMI",
		FactorsTitle:   "What lowers the index 📉",
		MenuConditions: "📊 Conditions",
		MenuRate:       "🎯 Rate",
		MenuForecast:   "🔮 Forecast",
		Motivators: [3]string{
			"Every rating makes your forecast sharper 🎯",
			"You just gave your future self a little more clarity 🔮",
			"A small step today — a smarter forecast tomorrow 💫",
		},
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
			"/digest — утренняя сводка\n" +
			"/unlink — отвязать геопозицию и удалить профиль\n" +
			"/help — эта справка",
		NotLinked:      "Мы ещё не знакомы 🙈 Нажми /start — и начнём!",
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
		AskBirthDate:   "Хочешь гороскоп и астро-признаки? ✨ Отправь дату рождения в формате ГГГГ-ММ-ДД — или нажми Skip",
		BirthSaved:     "Записал! ☀️ Солнце в знаке %s — теперь в твоём профиле есть астрология ✨",
		BirthInvalid:   "Не понял дату. Формат: ГГГГ-ММ-ДД, например 1990-08-01.",
		DigestMorning:  "Доброе утро, %s! ☀️ Сегодня качество дня: %.1f/100",
		DigestPrompt:   "Как чувствовал себя вчера? Оцени одной командой: /rate 75 👆",
		DigestFoot:     "Дайджест присылается каждое утро. Отключить: /digest off",
		SetDigest:      "Утренний дайджест: %s. Задай час командой /digest 8 (0–23) или /digest off.",
		Failed:         "Ошибка бэкенда: %s. Попробуй позже.",
		RateValue:      "Оцени от 0 до 100, например /rate 75.",
		ConditionsFoot: "Данные: Open-Meteo · NOAA · ИПГ Росгидромет",
		FactorsTitle:   "Что снижает индекс 📉",
		MenuConditions: "📊 Условия",
		MenuRate:       "🎯 Оценить",
		MenuForecast:   "🔮 Прогноз",
		Motivators: [3]string{
			"Каждая оценка делает прогноз точнее 🎯",
			"Ты только что подарил будущему себе чуть больше ясности 🔮",
			"Маленький шаг сегодня — умный прогноз завтра 💫",
		},
	},
}

func Get(lang string) Msgs { return cat[Norm(lang)] }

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
