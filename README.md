# personal_status_predictor — Telegram-клиент

Telegram-бот — клиент [personal_status_predictor_backend](https://github.com/sknsdev/personal_status_predictor_backend): показывает природные условия, индекс качества дня, принимает самооценки, прогнозирует самочувствие на завтра.

## Возможности

| Команда | Что делает |
|---|---|
| `/start` | Регистрация: имя → геопозиция (кнопка) → пользователь в бэкенде + персональный API-токен |
| `/conditions` | Среда сейчас: температура, давление+тренд, влажность, ветер, UV, EAQI/PM2.5, фаза Луны, знак Солнца, ретро-планеты + **индекс качества дня** с факторами |
| `/rate 75` (или кнопки) | Самооценка 0–100 — одна на день, по местному времени |
| `/forecast` | Прогноз самочувствия на завтра: значение, доверие, диапазон, модель (ridge по 15 признакам) |
| `/horoscope` | Гороскоп вашего знака (freehoroscopeapi) |
| `/profile` | Топ личных триггеров из ML-модели |
| `/export` | Выгрузка всех ваших данных JSON-файлом |
| `/setbirthdate ГГГГ-ММ-ДД` | Дата рождения → знак Солнца, астро-признаки в модели |
| `/digest 8` / `/digest off` | Утреннее напоминание в 8:00 вашего часового пояса: индекс дня + «как чувствовали себя вчера?» |
| `/unlink` | Удалить привязку чата |

Языки: русский/английский (по `language_code` пользователя Telegram).

## Rich Messages и кнопки

Все «лицевые» сообщения бота — **Telegram Rich Messages** (Bot API 10.3, `sendRichMessage`): заголовки, таблицы (bordered/striped), раскрываемые цитаты и `<details>`, футеры, разделители.

- «Качество дня» — таблица показателей + свёрнутая цитата «Что снижает индекс 📉»
- «Прогноз» — цитата с прогнозом + таблица завтра + `<details>` «Как считается 🧮»
- Подтверждение оценки — жирная строка «Сохранено: 75/100 ✅», счётчик оценок, разделитель и мотиватор (ротация из 3 фраз)
- Гороскоп — заголовок с эмодзи-знаком («♑ Козерог — сегодня»), текст цитатой, футер
- После регистрации и `/help` — **quick-menu**: inline-кнопки «📊 Условия · 🎯 Оценить · 🔮 Прогноз» (колбэки `cond`/`rate`/`fc`)
- Регистрация: кнопка геопозиции `request_location`, шаг даты рождения с кнопкой «Пропустить»

На серверах без `sendRichMessage` бот **автоматически** фолбэкится на классический `sendMessage` (parse_mode=HTML): таблицы → строки «ключ: значение», заголовки → жирный текст, `<details>` → «▸ сводка» (конвертер `RichToPlainHTML`).

## Архитектура

- **Go 1.27, только stdlib** — без внешних зависимостей
- Long polling Telegram Bot API (`getUpdates`) — вебхук и белый IP не нужны
- Состояние привязок `chat_id → user_id/api_token` — JSON-файл (`PSP_STATE_PATH`), atomic write
- Дайджест-тикер раз в минуту сверяет местное время каждого чата с его `digest_hour`
- Ошибки бэкенда транслируются пользователю в его языке

```
cmd/bot/main.go          — запуск, graceful shutdown
internal/tg/tg.go        — минимальный клиент Bot API (polling, sendMessage, кнопки, sendDocument, getMe)
internal/tg/rich.go      — билдеры Rich Messages (таблицы, цитаты, details) + фолбэк-конвертер RichToPlainHTML
internal/api/api.go      — клиент REST-API PSP (users/ratings/conditions/forecast/horoscope/profile/export)
internal/state/state.go  — JSON-хранилище привязок
internal/i18n/i18n.go    — тексты ru/en, подписи факторов, фаз Луны, эмодзи-знаки
internal/bot/bot.go      — диалоги и команды, rich-рендеринг, quick-menu (+ bot_test.go — юнит-тесты на mock-серверах)
```

## Запуск

1. Создайте бота у [@BotFather](https://t.me/BotFather) → получите токен.
2. Бэкенд должен работать (по умолчанию `http://localhost:8080`).

```powershell
$env:PSP_BOT_TOKEN = "<токен от BotFather>"
go run ./cmd/bot
```

либо через скрипт (сам читает `.env`):

```powershell
powershell -ExecutionPolicy Bypass -File scripts\start.ps1
```

| Переменная | По умолчанию | Описание |
|---|---|---|
| `PSP_BOT_TOKEN` | — (обязательна) | Токен бота из @BotFather |
| `PSP_API_URL` | `http://localhost:8080` | URL PSP-бэкенда |
| `PSP_STATE_PATH` | `telegram_state.json` | Файл привязок чатов |
| `PSP_POLL_TIMEOUT` | `30` | Таймаут long polling, сек |

## Тесты

```powershell
go test ./...
```

Покрыто: диалог регистрации (start → имя → геопозиция → привязка → birth → skip), `/rate` командой и inline-кнопкой, защита «не привязан», персистентность state-файла, нормализация локалей, утренний дайджест (отправка по часу, дедуп за день, выключенный чат не трогается).
