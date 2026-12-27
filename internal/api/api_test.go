package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRedeemTelegramLink(t *testing.T) {
	var gotCode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" || r.URL.Path != "/api/v1/telegram/redeem" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Code string `json:"code"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotCode = body.Code
		if body.Code == "ABCD1234" {
			fmt.Fprintf(w, `{"user":{"id":7,"name":"Petya","timezone":"Europe/Moscow","locale":"ru"},"api_token":"sess"}`)
			return
		}
		w.WriteHeader(400)
		fmt.Fprintf(w, `{"error":{"code":"telegram_code_invalid","message":"bad code"}}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "")
	u, tok, err := c.RedeemTelegramLink(context.Background(), "ABCD1234")
	if err != nil {
		t.Fatalf("redeem: %v", err)
	}
	if gotCode != "ABCD1234" || u.ID != 7 || u.Name != "Petya" || tok != "sess" {
		t.Fatalf("code=%q user=%+v tok=%q", gotCode, u, tok)
	}
	_, _, err = c.RedeemTelegramLink(context.Background(), "BAD")
	if !IsCode(err, "telegram_code_invalid") || HTTPStatus(err) != 400 {
		t.Fatalf("invalid code err = %v (code match=%v status=%d)", err, IsCode(err, "telegram_code_invalid"), HTTPStatus(err))
	}
	if IsAuthRequired(err) {
		t.Fatal("telegram_code_invalid must not look like auth_required")
	}
}

func TestRevokeTelegramSessionAndAuthError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer sess" {
			w.WriteHeader(401)
			fmt.Fprintf(w, `{"error":{"code":"auth_required","message":"revoked"}}`)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api/v1/users/7/telegram/unlink" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		fmt.Fprintf(w, `{"linked":false}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "sess")
	if err := c.RevokeTelegramSession(context.Background(), 7); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	bad := NewClient(srv.URL, "other")
	err := bad.RevokeTelegramSession(context.Background(), 7)
	if !IsAuthRequired(err) || HTTPStatus(err) != 401 {
		t.Fatalf("revoked err = %v, want auth_required 401", err)
	}
}

func TestPostRatingSendsRatedAtAndRatedFor(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewDecoder(r.Body).Decode(&body)
		fmt.Fprintf(w, `{"id":1,"value":75,"rated_on":"2026-12-08","rated_for":"2026-12-08"}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "tok")
	before := time.Now().UTC().Add(-time.Second)
	r, err := c.PostRating(context.Background(), 7, 75, "")
	if err != nil {
		t.Fatalf("post rating: %v", err)
	}
	if r.RatedFor != "2026-12-08" {
		t.Fatalf("rated_for = %q", r.RatedFor)
	}
	ratedAt, _ := body["rated_at"].(string)
	ts, err := time.Parse(time.RFC3339, ratedAt)
	if err != nil {
		t.Fatalf("rated_at %q not RFC3339: %v", ratedAt, err)
	}
	if ts.Before(before) {
		t.Fatalf("rated_at %v too old", ts)
	}
	if _, ok := body["rated_for"]; ok {
		t.Fatalf("rated_for sent when not requested: %v", body)
	}
	if _, err := c.PostRatingFor(context.Background(), 7, 75, "2026-12-08T10:00:00Z", "2026-12-08"); err != nil {
		t.Fatalf("post rating for: %v", err)
	}
	if body["rated_for"] != "2026-12-08" || body["rated_at"] != "2026-12-08T10:00:00Z" {
		t.Fatalf("PostRatingFor body = %v", body)
	}
}

func TestListRatingsParsesRatedFor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"items":[{"id":1,"value":80,"rated_on":"2026-12-07","rated_for":"2026-12-08"}]}`)
	}))
	defer srv.Close()
	items, err := NewClient(srv.URL, "tok").ListRatings(context.Background(), 7)
	if err != nil {
		t.Fatalf("list ratings: %v", err)
	}
	if len(items) != 1 || items[0].RatedFor != "2026-12-08" || items[0].RatedOn != "2026-12-07" {
		t.Fatalf("items = %+v", items)
	}
}
