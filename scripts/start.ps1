# Запуск телеграм-бота personal_status_predictor.
# 1) Получите токен у @BotFather (https://t.me/BotFather), команда /newbot.
# 2) Убедитесь, что бэкенд работает (по умолчанию http://localhost:8080).
# 3) Заполните .env (см. .env.example) или экспортируйте переменные вручную.
# 4) Запустите этот скрипт: powershell -ExecutionPolicy Bypass -File scripts\start.ps1

param(
    [string]$BotToken = "",
    [string]$ApiUrl = "http://localhost:8080",
    [string]$StatePath = "telegram_state.json"
)

# минимальный .env-загрузчик (не перезаписывает уже установленные переменные)
if (Test-Path ".env") {
    Get-Content ".env" | ForEach-Object {
        $line = $_.Trim()
        if ($line -and -not $line.StartsWith("#")) {
            $i = $line.IndexOf("=")
            if ($i -gt 0) {
                $k = $line.Substring(0, $i).Trim()
                $v = $line.Substring($i + 1).Trim('"')
                if (-not [Environment]::GetEnvironmentVariable($k)) {
                    [Environment]::SetEnvironmentVariable($k, $v)
                }
            }
        }
    }
}

$env:PSP_BOT_TOKEN = if ($BotToken) { $BotToken } else { [Environment]::GetEnvironmentVariable("PSP_BOT_TOKEN") }
$env:PSP_API_URL = $ApiUrl
$env:PSP_STATE_PATH = $StatePath

if (-not $env:PSP_BOT_TOKEN) {
    Write-Host "PSP_BOT_TOKEN не задан: создайте бота у @BotFather и передайте токен (-BotToken ... или в .env)." -ForegroundColor Red
    exit 1
}

Write-Host "psp telegram bot: api=$ApiUrl state=$StatePath" -ForegroundColor Green
$env:Path += ";C:\Program Files\Go\bin"
go run ./cmd/bot
