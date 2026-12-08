// Package tg — минимальный клиент Telegram Bot API на stdlib.
// Поддерживает только то, что нужно боту: long polling, sendMessage
// (с reply/inline клавиатурами), sendChatAction, answerCallbackQuery.
package tg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultBase = "https://api.telegram.org"

type Client struct {
	http  *http.Client
	token string
	base  string
}

func NewClient(token string) *Client {
	return &Client{
		http:  &http.Client{Timeout: 60 * time.Second},
		token: token,
		base:  defaultBase,
	}
}

// SetBaseURL — для тестов (mock-сервер).
func (c *Client) SetBaseURL(u string) { c.base = u }

// GetMe — проверка токена и имя бота (fail-fast при запуске).
func (c *Client) GetMe(ctx context.Context) (*User, error) {
	raw, err := c.call(ctx, "getMe", nil)
	if err != nil {
		return nil, err
	}
	var me User
	if err := json.Unmarshal(raw, &me); err != nil {
		return nil, fmt.Errorf("tg getMe: %w", err)
	}
	return &me, nil
}

func (c *Client) call(ctx context.Context, method string, payload any) (json.RawMessage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST",
		c.base+"/bot"+c.token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("tg %s: HTTP %d: %.200s", method, resp.StatusCode, raw)
	}
	var env struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("tg %s: %w", method, err)
	}
	if !env.OK {
		return nil, fmt.Errorf("tg %s: %s", method, env.Description)
	}
	return env.Result, nil
}

// ---- типы обновлений ----

type Update struct {
	UpdateID int64      `json:"update_id"`
	Message  *Message   `json:"message"`
	Callback *CallbackQ `json:"callback_query"`
}

type User struct {
	ID           int64  `json:"id"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	Username     string `json:"username"`
	LanguageCode string `json:"language_code"`
}

type Message struct {
	MessageID int64           `json:"message_id"`
	From      *User           `json:"from"`
	Chat      *Chat           `json:"chat"`
	Text      string          `json:"text"`
	Location  *Location       `json:"location"`
	ReplyTo   *Message        `json:"reply_to_message"`
	Contact   json.RawMessage `json:"contact,omitempty"`
}

type Chat struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
	Type      string `json:"type"`
}

type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type CallbackQ struct {
	ID      string   `json:"id"`
	From    *User    `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

// GetUpdates — long polling. offset — следующий update_id (0 = с начала).
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	payload := map[string]any{
		"timeout":         timeoutSec,
		"allowed_updates": []string{"message", "callback_query"},
	}
	if offset > 0 {
		payload["offset"] = offset
	}
	raw, err := c.call(ctx, "getUpdates", payload)
	if err != nil {
		return nil, err
	}
	var ups []Update
	if err := json.Unmarshal(raw, &ups); err != nil {
		return nil, fmt.Errorf("tg getUpdates: %w", err)
	}
	return ups, nil
}

// ---- отправка ----

type ReplyButton struct {
	Text string `json:"text"`
	// Location=true → кнопка «отправить геолокацию».
	Location bool `json:"request_location,omitempty"`
}

type InlineButton struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

type ReplyMarkup struct {
	Keyboard [][]ReplyButton  `json:"keyboard,omitempty"`
	Resize   bool             `json:"resize_keyboard,omitempty"`
	OneTime  bool             `json:"one_time_keyboard,omitempty"`
	Remove   bool             `json:"remove_keyboard,omitempty"`
	Inline   [][]InlineButton `json:"inline_keyboard,omitempty"`
}

type sendMessageReq struct {
	ChatID      string       `json:"chat_id"`
	Text        string       `json:"text"`
	ParseMode   string       `json:"parse_mode,omitempty"`
	ReplyMarkup *ReplyMarkup `json:"reply_markup,omitempty"`
}

func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, markup *ReplyMarkup) error {
	_, err := c.call(ctx, "sendMessage", sendMessageReq{
		ChatID:      strconv.FormatInt(chatID, 10),
		Text:        text,
		ParseMode:   "HTML",
		ReplyMarkup: markup,
	})
	return err
}

// ---- Rich Messages (Bot API 10.3) ----

// richMessage — payload rich_message для sendRichMessage.
type richMessage struct {
	HTML                string `json:"html"`
	SkipEntityDetection bool   `json:"skip_entity_detection"`
}

// sendRichReq — тело запроса sendRichMessage.
type sendRichReq struct {
	ChatID      string       `json:"chat_id"`
	RichMessage richMessage  `json:"rich_message"`
	ReplyMarkup *ReplyMarkup `json:"reply_markup,omitempty"`
}

// SendRichMessage отправляет rich-сообщение (HTML-режим) через метод
// sendRichMessage. html должен быть сформирован билдерами из rich.go
// (они эскейпят текст автоматически).
func (c *Client) SendRichMessage(ctx context.Context, chatID int64, html string, markup *ReplyMarkup) error {
	_, err := c.call(ctx, "sendRichMessage", sendRichReq{
		ChatID: strconv.FormatInt(chatID, 10),
		RichMessage: richMessage{
			HTML:                html,
			SkipEntityDetection: false,
		},
		ReplyMarkup: markup,
	})
	return err
}

// SendRichOrFallback отправляет rich-сообщение; если метод sendRichMessage
// недоступен на сервере (METHOD_NOT_FOUND / описание с "method" / HTTP 404),
// фолбэчится на классический sendMessage (parse_mode=HTML) с безопасным
// подмножеством тегов: RichToPlainHTML вырезает/конвертирует всё, что
// классический sendMessage не поддерживает. Если и фолбэк не удался —
// возвращается ИСХОДНАЯ ошибка sendRichMessage.
func (c *Client) SendRichOrFallback(ctx context.Context, chatID int64, html string, markup *ReplyMarkup) error {
	err := c.SendRichMessage(ctx, chatID, html, markup)
	if err == nil {
		return nil
	}
	if !richMethodUnavailable(err) {
		return err
	}
	_, fbErr := c.call(ctx, "sendMessage", sendMessageReq{
		ChatID:      strconv.FormatInt(chatID, 10),
		Text:        RichToPlainHTML(html),
		ParseMode:   "HTML",
		ReplyMarkup: markup,
	})
	if fbErr != nil {
		return err // исходная ошибка sendRichMessage
	}
	return nil
}

// richMethodUnavailable — признак того, что сервер не знает sendRichMessage.
func richMethodUnavailable(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "method_not_found") ||
		strings.Contains(s, "method") ||
		strings.Contains(s, "http 404")
}

func (c *Client) SendChatAction(ctx context.Context, chatID int64, action string) {
	_, _ = c.call(ctx, "sendChatAction", map[string]any{
		"chat_id": chatID, "action": action,
	})
}

func (c *Client) AnswerCallback(ctx context.Context, callbackID, text string) error {
	payload := map[string]any{"callback_query_id": callbackID}
	if text != "" {
		payload["text"] = text
	}
	_, err := c.call(ctx, "answerCallbackQuery", payload)
	return err
}

// ---- вспомогательные конструкторы разметки ----

func ReplyKB(rows ...[]ReplyButton) *ReplyMarkup {
	return &ReplyMarkup{Keyboard: rows, Resize: true, OneTime: true}
}

// ReplyMenuKB — ПОСТОЯННАЯ reply-клавиатура (resize=true, БЕЗ one_time):
// остаётся на экране после нажатия кнопок. Для главного меню бота.
func ReplyMenuKB(rows ...[]ReplyButton) *ReplyMarkup {
	return &ReplyMarkup{Keyboard: rows, Resize: true}
}

func InlineKB(rows ...[]InlineButton) *ReplyMarkup {
	var grid [][]InlineButton
	for _, r := range rows {
		grid = append(grid, r)
	}
	return &ReplyMarkup{Inline: grid}
}

func RemoveKB() *ReplyMarkup { return &ReplyMarkup{Remove: true} }

// FileURL — прямая ссылка на файл по file_id (для отправки пользователю).
func (c *Client) FileURL(fileID string) string {
	return c.base + "/file/bot" + c.token + "/" + url.PathEscape(fileID)
}

// SendDocument — multipart-отправка файла (sendDocument).
func (c *Client) SendDocument(ctx context.Context, chatID int64, filename, mime string, data []byte) error {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("chat_id", strconv.FormatInt(chatID, 10))
	fw, err := w.CreateFormFile("document", filename)
	if err != nil {
		return err
	}
	if _, err := fw.Write(data); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST",
		c.base+"/bot"+c.token+"/sendDocument", &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return fmt.Errorf("tg sendDocument: HTTP %d: %.200s", resp.StatusCode, raw)
	}
	var env struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if !env.OK {
		return fmt.Errorf("tg sendDocument: %s", env.Description)
	}
	return nil
}
