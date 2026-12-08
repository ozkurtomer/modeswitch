package slack

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetSet(t *testing.T) {
	var saved Status
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer xoxp-test" {
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "invalid_auth"})
			return
		}
		switch r.URL.Path {
		case "/users.profile.get":
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "profile": saved})
		case "/users.profile.set":
			r.ParseForm()
			json.Unmarshal([]byte(r.Form.Get("profile")), &saved)
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "profile": saved})
		}
	}))
	defer srv.Close()

	c := New("xoxp-test")
	c.BaseURL = srv.URL
	ctx := context.Background()
	if err := c.Set(ctx, Status{Text: "Deep work", Emoji: ":headphones:"}); err != nil {
		t.Fatal(err)
	}
	got, err := c.Get(ctx)
	if err != nil || got.Text != "Deep work" || got.Emoji != ":headphones:" {
		t.Fatalf("got %+v err %v", got, err)
	}

	bad := New("wrong")
	bad.BaseURL = srv.URL
	if _, err := bad.Get(ctx); err == nil || err.Error() != "slack users.profile.get: invalid_auth" {
		t.Fatalf("want invalid_auth, got %v", err)
	}
	if _, err := New("").Get(ctx); !errors.Is(err, ErrNoToken) {
		t.Fatalf("want ErrNoToken, got %v", err)
	}
}
