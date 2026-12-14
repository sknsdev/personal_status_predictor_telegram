// Package state — привязка Telegram-чатов к пользователям PSP-бэкенда.
// Хранится в JSON-файле (PSP_STATE_PATH), доступ под mutex.
package state

import (
	"encoding/json"
	"os"
	"sync"
)

// Chat — связка телеграм-чата с пользователем бэкенда.
type Chat struct {
	ChatID       int64  `json:"chat_id"`
	UserID       int64  `json:"user_id"`
	ApiToken     string `json:"api_token"`
	Name         string `json:"name"`
	Locale       string `json:"locale"`         // "ru" | "en"
	LastDigestOn string `json:"last_digest_on"` // YYYY-MM-DD местного дня
	LastRateOn   string `json:"last_rate_on"`   // YYYY-MM-DD местного дня
	DigestHour   int    `json:"digest_hour"`    // час напоминаний 0..23, -1 = выкл
	RateHour     int    `json:"rate_hour"`      // час вечерней оценки 0..23, -1 = выкл
	// SeenIntro — показывалось ли вступление про индекс.
	SeenIntro bool `json:"seen_intro"`
	// RemOffered — предлагали ли уже включить напоминания (легаси-оффер).
	RemOffered bool `json:"rem_offered"`
}

type Store struct {
	mu    sync.Mutex
	path  string
	chats map[int64]*Chat
}

func Load(path string) (*Store, error) {
	s := &Store{path: path, chats: map[int64]*Chat{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(raw, &s.chats); err != nil {
		return nil, err
	}
	// Совместимость: в старых state-файлах нет rate_hour — после Unmarshal
	// он равен 0. Ноль невалиден (пикер предлагает только 18..23),
	// трактуем как «выключено» (-1).
	for _, c := range s.chats {
		if c.RateHour == 0 {
			c.RateHour = -1
		}
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.chats, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) Get(chatID int64) (*Chat, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.chats[chatID]
	if !ok {
		return nil, false
	}
	cp := *c
	return &cp, true
}

func (s *Store) Put(c *Chat) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chats[c.ChatID] = c
	return s.saveLocked()
}

func (s *Store) Update(chatID int64, fn func(c *Chat)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.chats[chatID]
	if !ok {
		return nil
	}
	fn(c)
	return s.saveLocked()
}

// All — снапшот всех чатов (для дайджест-тикера).
func (s *Store) All() []Chat {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Chat, 0, len(s.chats))
	for _, c := range s.chats {
		out = append(out, *c)
	}
	return out
}

func (s *Store) Delete(chatID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.chats, chatID)
	return s.saveLocked()
}
