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
	WelcomeLinked   string
	WelcomeNew      string
	AskName         string
	AskLocation     string
	AskLocationHint string
	Linked          string
	HelpHeader      string
	HelpBody        string
	NotLinked       string
	AskRating       string
	Rated           string
	RatedOn         string
	ConditionsHdr   string
	NoConditions    string
	ForecastHdr     string
	ForecastBody    string
	HoroscopeHdr    string
	ProfileHdr      string
	ProfileLow      string
	ExportCaption   string
	Unlinked        string
	AlreadyLinked   string
	AskBirthDate    string
	BirthSaved      string
	BirthInvalid    string
	DigestMorning   string
	DigestPrompt    string
	SetDigest       string
	Failed          string
	RateValue       string
}

var cat = map[string]Msgs{
	"en": {
		WelcomeLinked:   "Welcome back, %s! Your environment snapshot is one command away — /conditions.",
		WelcomeNew:      "Welcome! I will track how nature affects your well-being.\n\nFirst, two questions.",
		AskName:         "What should I call you?",
		AskLocation:     "Nice to meet you, %s! Now send me your location — tap the button below (I need it for weather, air and climate).",
		AskLocationHint: "You can also send any location via the attachment (📎) menu — Location.",
		Linked:          "Done! You are registered as user #%d (timezone %s).\n\nYour personal API token (save it — you'll need it for other clients):\n<code>%s</code>\n\nCheck /help for what I can do.",
		HelpHeader:      "🤖 What I can do:",
		HelpBody: "/conditions — today's environment + day quality index\n" +
			"/rate — rate how you feel (0–100)\n" +
			"/forecast — how you'll feel tomorrow\n" +
			"/horoscope — your sign's horoscope\n" +
			"/profile — your personal trigger factors\n" +
			"/export — download your data (JSON)\n" +
			"/setbirthdate YYYY-MM-DD — for horoscope & astrology\n" +
			"/digest — morning reminder on/off\n" +
			"/unlink — forget me",
		NotLinked:     "I don't know you yet — press /start to begin.",
		AskRating:     "How do you feel right now? Tap or type /rate 0–100.",
		Rated:         "Saved: %d/100",
		RatedOn:       "(day %s)",
		ConditionsHdr: "🌍 Day quality: %.0f/100",
		NoConditions:  "Could not fetch conditions right now, try later.",
		ForecastHdr:   "🔮 Tomorrow (%s):",
		ForecastBody:  "Predicted well-being: %.0f/100 (%s, %s)\nRange: %.0f–%.0f\nModel: %d samples, R²=%.2f\nWeather: %.1f…%.1f °C, day index %.0f\n🌙 %s · retro planets: %d",
		HoroscopeHdr:  "🪐 %s, %s:",
		ProfileHdr:    "🎯 Your top trigger factors:",
		ProfileLow:    "Not enough ratings yet — need at least 5 days. Keep rating!",
		ExportCaption: "Your data export (JSON).",
		Unlinked:      "Forgotten. Press /start to register again.",
		AlreadyLinked: "You're already linked as user #%d. /unlink first to re-register.",
		AskBirthDate:  "Send your birth date as YYYY-MM-DD (or /skip).",
		BirthSaved:    "Saved — your Sun sign is %s.",
		BirthInvalid:  "Unrecognized date. Format: YYYY-MM-DD, e.g. 1990-08-01.",
		DigestMorning: "☀️ Morning, %s! Day quality today: %.0f/100.",
		DigestPrompt:  "How did you feel yesterday? /rate with the day in mind.",
		SetDigest:     "Morning digest: %s. Set the hour with /digest 8 (0–23) or /digest off.",
		Failed:        "Backend error: %s. Try again later.",
		RateValue:     "Please rate 0–100, e.g. /rate 75.",
	},
	"ru": {
		WelcomeLinked:   "С возвращением, %s! Снимок среды — по команде /conditions.",
		WelcomeNew:      "Привет! Я буду отслеживать, как природа влияет на твоё самочувствие.\n\nСначала пара вопросов.",
		AskName:         "Как тебя зовут?",
		AskLocation:     "Приятно познакомиться, %s! Теперь отправь свою геопозицию — кнопка ниже (нужна для погоды, воздуха и климата).",
		AskLocationHint: "Можно и через меню вложения (📎) — «Геопозиция».",
		Linked:          "Готово! Ты зарегистрирован как пользователь #%d (часовой пояс %s).\n\nТвой персональный API-токен (сохрани — пригодится для других клиентов):\n<code>%s</code>\n\nСписок возможностей — /help.",
		HelpHeader:      "🤖 Что я умею:",
		HelpBody: "/conditions — среда сегодня + индекс качества дня\n" +
			"/rate — оценить самочувствие (0–100)\n" +
			"/forecast — как ты будешь чувствовать себя завтра\n" +
			"/horoscope — гороскоп твоего знака\n" +
			"/profile — твои личные триггеры\n" +
			"/export — выгрузка твоих данных (JSON)\n" +
			"/setbirthdate ГГГГ-ММ-ДД — для гороскопа и астрологии\n" +
			"/digest — утреннее напоминание вкл/выкл\n" +
			"/unlink — забыть меня",
		NotLinked:     "Мы ещё не знакомы — нажми /start.",
		AskRating:     "Как ты себя чувствуешь? Нажми кнопку или набери /rate 0–100.",
		Rated:         "Сохранено: %d/100",
		RatedOn:       "(день %s)",
		ConditionsHdr: "🌍 Качество дня: %.0f/100",
		NoConditions:  "Не удалось получить данные о среде, попробуй позже.",
		ForecastHdr:   "🔮 Завтра (%s):",
		ForecastBody:  "Прогноз самочувствия: %.0f/100 (%s, %s)\nДиапазон: %.0f–%.0f\nМодель: %d оценок, R²=%.2f\nПогода: %.1f…%.1f °C, индекс дня %.0f\n🌙 %s · ретро-планет: %d",
		HoroscopeHdr:  "🪐 %s, %s:",
		ProfileHdr:    "🎯 Твои главные триггеры:",
		ProfileLow:    "Оценок пока мало — нужно минимум 5 дней. Продолжай оценивать!",
		ExportCaption: "Экспорт твоих данных (JSON).",
		Unlinked:      "Забыли. Нажми /start для новой регистрации.",
		AlreadyLinked: "Ты уже привязан как пользователь #%d. Сначала /unlink.",
		AskBirthDate:  "Отправь дату рождения в формате ГГГГ-ММ-ДД (или /skip).",
		BirthSaved:    "Сохранено — твой знак Солнца: %s.",
		BirthInvalid:  "Не понял дату. Формат: ГГГГ-ММ-ДД, например 1990-08-01.",
		DigestMorning: "☀️ Доброе утро, %s! Качество дня сегодня: %.0f/100.",
		DigestPrompt:  "Как чувствовал себя вчера? Оцени через /rate.",
		SetDigest:     "Утренний дайджест: %s. Задай час командой /digest 8 (0–23) или /digest off.",
		Failed:        "Ошибка бэкенда: %s. Попробуй позже.",
		RateValue:     "Оцени от 0 до 100, например /rate 75.",
	},
}

func Get(lang string) Msgs { return cat[Norm(lang)] }

// FactorLabel — русские подписи факторов индекса (id из бэкенда).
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
