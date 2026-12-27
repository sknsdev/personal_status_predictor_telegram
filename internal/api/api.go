// Package api — клиент REST-API personal_status_predictor.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

type Client struct {
	Base  string // например https://psp.fq3.ru или http://localhost:8080
	Token string // api_token пользователя
	HTTP  *http.Client
	Admin string // PSP_ADMIN_TOKEN (опционально, пока не используется)
}

func NewClient(base, token string) *Client {
	return &Client{Base: base, Token: token, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Error — единый формат ошибок бэкенда {"error":{code,message}}.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	HTTP    int    `json:"-"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// IsCode — совпадает ли код ошибки бэкенда с ожидаемым.
func IsCode(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

// HTTPStatus — HTTP-статус ошибки бэкенда (0, если ошибка не от API).
func HTTPStatus(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.HTTP
	}
	return 0
}

// IsAuthRequired — сессия отозвана или токен недействителен (401 auth_required).
func IsAuthRequired(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Code == "auth_required" || e.HTTP == http.StatusUnauthorized)
}

func (c *Client) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		var env struct {
			Error Error `json:"error"`
		}
		_ = json.Unmarshal(raw, &env)
		if env.Error.Code != "" {
			env.Error.HTTP = resp.StatusCode
			return nil, &env.Error
		}
		return nil, fmt.Errorf("psp: HTTP %d: %.200s", resp.StatusCode, raw)
	}
	return raw, nil
}

// ---- модели (подмножество, нужное боту) ----

type User struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Timezone  string  `json:"timezone"`
	Locale    string  `json:"locale"`
	BirthDate *string `json:"birth_date"`
	SunSign   string  `json:"sun_sign"`
}

type IndexFactor struct {
	Name  string  `json:"name"`
	Delta float64 `json:"delta"`
}

type DayIndex struct {
	Score   float64       `json:"score"`
	Factors []IndexFactor `json:"factors"`
}

// PersonalAspect — один аспект транзита к натальной карте.
type PersonalAspect struct {
	Type string  `json:"type"` // trine, square, ...
	A    string  `json:"a"`    // транзитное тело ("Moon")
	B    string  `json:"b"`    // натальная точка ("natal Sun")
	Orb  float64 `json:"orb"`
}

// Personal — персональный блок индекса (астро-часть при наличии даты
// рождения; ml_* — личная ML-поправка на отклонениях от норм).
type Personal struct {
	SunSign          string           `json:"sun_sign"`
	SunLongitude     float64          `json:"sun_longitude"`
	Aspects          []PersonalAspect `json:"aspects"`
	MoonHarmony      string           `json:"moon_harmony"` // "harmonious" | "tense" | ""
	Delta            float64          `json:"delta"`
	PersonalDayIndex float64          `json:"personal_day_index"`
	MlDelta          float64          `json:"ml_delta"`
	MlSamples        int              `json:"ml_samples"`
	MlConfidence     string           `json:"ml_confidence"` // "none" | "low" | "medium" | "high"
	NormMode         string           `json:"norm_mode,omitempty"`
}

type Conditions struct {
	Location struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Timezone  string  `json:"timezone"`
	} `json:"location"`
	Weather *struct {
		TemperatureC    float64 `json:"temperature_c"`
		HumidityPct     float64 `json:"humidity_pct"`
		PressureMSLHpa  float64 `json:"pressure_msl_hpa"`
		PressureTrend3h float64 `json:"pressure_trend_3h_hpa"`
		WindSpeedKmh    float64 `json:"wind_speed_kmh"`
		PrecipitationMM float64 `json:"precipitation_mm"`
		UVIndex         float64 `json:"uv_index"`
	} `json:"weather,omitempty"`
	AirQuality *struct {
		EuropeanAQI float64            `json:"european_aqi"`
		PM25        float64            `json:"pm2_5"`
		Pollen      map[string]float64 `json:"pollen,omitempty"`
	} `json:"air_quality,omitempty"`
	Astro *struct {
		MoonPhase        string  `json:"moon_phase"`
		MoonIllumination float64 `json:"moon_illumination"`
		SunSign          string  `json:"sun_sign"`
		RetroCount       int     `json:"retro_count"`
	} `json:"astro,omitempty"`
	DayIndex *DayIndex         `json:"day_index,omitempty"`
	Personal *Personal         `json:"personal,omitempty"`
	Errors   map[string]string `json:"errors,omitempty"`
}

type Rating struct {
	ID       int64  `json:"id"`
	Value    int    `json:"value"`
	RatedOn  string `json:"rated_on"`
	RatedFor string `json:"rated_for,omitempty"` // целевой местный день оценки
}

type Prediction struct {
	Value      float64 `json:"value"`
	Confidence string  `json:"confidence"`
	Method     string  `json:"method"`
	RangeLow   float64 `json:"range_low"`
	RangeHigh  float64 `json:"range_high"`
}

type ForecastResp struct {
	Prediction Prediction `json:"prediction"`
	Model      struct {
		Samples    int     `json:"samples"`
		R2         float64 `json:"r2"`
		MeanRating float64 `json:"mean_rating"`
	} `json:"model"`
	Tomorrow struct {
		Date               string    `json:"date"`
		TempMaxC           float64   `json:"temp_max_c"`
		TempMinC           float64   `json:"temp_min_c"`
		PrecipitationSumMM float64   `json:"precipitation_sum_mm"`
		DayIndex           *DayIndex `json:"day_index,omitempty"`
		Astro              *struct {
			MoonPhase  string `json:"moon_phase"`
			RetroCount int    `json:"retro_count"`
		} `json:"astro,omitempty"`
	} `json:"tomorrow"`
}

type HoroscopeResp struct {
	Sign      string `json:"sign"`
	Language  string `json:"language"`
	Horoscope struct {
		Date      string `json:"date"`
		Horoscope string `json:"horoscope"`
	} `json:"horoscope"`
}

type ProfileFactor struct {
	Feature string  `json:"feature"`
	Label   string  `json:"label"`
	Weight  float64 `json:"weight"`
	Impact  float64 `json:"impact"`
}

type ProfileResp struct {
	UserID  int64           `json:"user_id"`
	Count   int             `json:"count"`
	Factors []ProfileFactor `json:"factors"`
}

// ---- вызовы ----

func (c *Client) CreateUser(ctx context.Context, name string, lat, lon float64, locale, birthDate string) (*User, string, error) {
	body := map[string]any{
		"name": name, "latitude": lat, "longitude": lon,
	}
	if locale != "" {
		body["locale"] = locale
	}
	if birthDate != "" {
		body["birth_date"] = birthDate
	}
	raw, err := c.do(ctx, "POST", "/api/v1/users", body)
	if err != nil {
		return nil, "", err
	}
	var u struct {
		User
		ApiToken string `json:"api_token"`
	}
	if err := json.Unmarshal(raw, &u); err != nil {
		return nil, "", err
	}
	return &u.User, u.ApiToken, nil
}

// RedeemTelegramLink — погасить одноразовый код привязки Telegram из
// приложения (POST /api/v1/telegram/redeem). Возвращает пользователя и
// scoped session-токен для этого бота.
func (c *Client) RedeemTelegramLink(ctx context.Context, code string) (*User, string, error) {
	raw, err := c.do(ctx, "POST", "/api/v1/telegram/redeem", map[string]any{"code": code})
	if err != nil {
		return nil, "", err
	}
	var out struct {
		User     User   `json:"user"`
		ApiToken string `json:"api_token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, "", err
	}
	return &out.User, out.ApiToken, nil
}

// RevokeTelegramSession — отозвать сессию бота для пользователя
// (POST /api/v1/users/{id}/telegram/unlink).
func (c *Client) RevokeTelegramSession(ctx context.Context, userID int64) error {
	_, err := c.do(ctx, "POST", "/api/v1/users/"+strconv.FormatInt(userID, 10)+"/telegram/unlink", map[string]any{})
	return err
}

func (c *Client) GetUser(ctx context.Context, id int64) (*User, error) {
	raw, err := c.do(ctx, "GET", "/api/v1/users/"+strconv.FormatInt(id, 10), nil)
	if err != nil {
		return nil, err
	}
	var u User
	return &u, json.Unmarshal(raw, &u)
}

func (c *Client) PatchUser(ctx context.Context, id int64, body map[string]any) (*User, error) {
	raw, err := c.do(ctx, "PATCH", "/api/v1/users/"+strconv.FormatInt(id, 10), body)
	if err != nil {
		return nil, err
	}
	var u User
	return &u, json.Unmarshal(raw, &u)
}

func (c *Client) Conditions(ctx context.Context, userID int64) (*Conditions, error) {
	raw, err := c.do(ctx, "GET", "/api/v1/conditions?user_id="+strconv.FormatInt(userID, 10), nil)
	if err != nil {
		return nil, err
	}
	var cs Conditions
	return &cs, json.Unmarshal(raw, &cs)
}

func (c *Client) PostRating(ctx context.Context, userID int64, value int, ratedAt string) (*Rating, error) {
	return c.PostRatingFor(ctx, userID, value, ratedAt, "")
}

// PostRatingFor — оценка с явным целевым днём (rated_for, YYYY-MM-DD).
// rated_at по умолчанию — текущий UTC в RFC3339.
func (c *Client) PostRatingFor(ctx context.Context, userID int64, value int, ratedAt, ratedFor string) (*Rating, error) {
	if ratedAt == "" {
		ratedAt = time.Now().UTC().Format(time.RFC3339)
	}
	body := map[string]any{"value": value, "rated_at": ratedAt}
	if ratedFor != "" {
		body["rated_for"] = ratedFor
	}
	raw, err := c.do(ctx, "POST", "/api/v1/users/"+strconv.FormatInt(userID, 10)+"/ratings", body)
	if err != nil {
		return nil, err
	}
	var r Rating
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (c *Client) ListRatings(ctx context.Context, userID int64) ([]Rating, error) {
	raw, err := c.do(ctx, "GET", "/api/v1/users/"+strconv.FormatInt(userID, 10)+"/ratings?limit=100", nil)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Items []Rating `json:"items"`
	}
	return resp.Items, json.Unmarshal(raw, &resp)
}

func (c *Client) Forecast(ctx context.Context, userID int64) (*ForecastResp, error) {
	raw, err := c.do(ctx, "GET", "/api/v1/users/"+strconv.FormatInt(userID, 10)+"/forecast", nil)
	if err != nil {
		return nil, err
	}
	var f ForecastResp
	return &f, json.Unmarshal(raw, &f)
}

func (c *Client) Horoscope(ctx context.Context, userID int64) (*HoroscopeResp, error) {
	raw, err := c.do(ctx, "GET", "/api/v1/horoscope?user_id="+strconv.FormatInt(userID, 10), nil)
	if err != nil {
		return nil, err
	}
	var h HoroscopeResp
	return &h, json.Unmarshal(raw, &h)
}

func (c *Client) Profile(ctx context.Context, userID int64) (*ProfileResp, error) {
	raw, err := c.do(ctx, "GET", "/api/v1/users/"+strconv.FormatInt(userID, 10)+"/profile", nil)
	if err != nil {
		return nil, err
	}
	var p ProfileResp
	return &p, json.Unmarshal(raw, &p)
}

func (c *Client) Backfill(ctx context.Context, userID int64, days int) error {
	_, err := c.do(ctx, "POST", "/api/v1/users/"+strconv.FormatInt(userID, 10)+"/backfill?days="+strconv.Itoa(days), nil)
	return err
}

// ExportJSON — сырые байты экспорта (для отправки файлом).
func (c *Client) ExportJSON(ctx context.Context, userID int64) ([]byte, error) {
	return c.do(ctx, "GET", "/api/v1/users/"+strconv.FormatInt(userID, 10)+"/export?format=json", nil)
}
