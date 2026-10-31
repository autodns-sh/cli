package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeCredentialFixture(t *testing.T, tok *savedToken) []byte {
	t.Helper()
	data, err := json.Marshal(tok)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(os.Getenv("HOME"), ".config", "autodns")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "token.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestUnsupportedCredentialsRejectedWithoutChangingFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unsupported credential made network request") }))
	defer server.Close()
	for _, raw := range []string{"gho_secret", "ghp_secret", "github_pat_secret", "other-secret"} {
		t.Run(raw[:3], func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			original := writeCredentialFixture(t, &savedToken{AccessToken: raw, Server: server.URL, ClientID: "client", RefreshToken: "refresh", ExpiresAt: time.Now().Add(-time.Minute)})
			_, err := loadToken()
			if err == nil || !strings.Contains(err.Error(), "autodns login") || strings.Contains(err.Error(), raw) {
				t.Fatalf("unsafe/missing error: %v", err)
			}
			data, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".config", "autodns", "token.json"))
			if err != nil || string(data) != string(original) {
				t.Fatal("credential file changed", err)
			}
		})
	}
}

func TestManualAndIncompleteOAuthCredentials(t *testing.T) {
	manual := &savedToken{AccessToken: "adns_k1_example"}
	got, err := refreshIfNeeded(manual)
	if err != nil || got != manual {
		t.Fatal("manual key needs no refresh metadata", err)
	}
	full := savedToken{AccessToken: "adns_t1_example", TokenType: "Bearer", ExpiresAt: time.Now().Add(time.Hour), RefreshToken: "refresh", Server: "https://example.com", ClientID: "client"}
	for _, field := range []string{"expiry", "refresh", "server", "client", "type"} {
		tok := full
		switch field {
		case "expiry":
			tok.ExpiresAt = time.Time{}
		case "refresh":
			tok.RefreshToken = ""
		case "server":
			tok.Server = ""
		case "client":
			tok.ClientID = ""
		case "type":
			tok.TokenType = ""
		}
		if _, err := refreshIfNeeded(&tok); err == nil {
			t.Fatal("accepted incomplete OAuth", field)
		}
	}
}

func TestRefreshUsesReloadedCredentials(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.Form.Get("client_id") != "new-client" || r.Form.Get("refresh_token") != "new-refresh" {
			t.Error("stale credential used")
		}
		json.NewEncoder(w).Encode(oauthTokenResponse{AccessToken: "adns_t1_successor", TokenType: "Bearer", RefreshToken: "next-refresh", ExpiresIn: 3600})
	}))
	defer server.Close()
	stale := &savedToken{AccessToken: "adns_t1_stale", TokenType: "Bearer", Server: "http://127.0.0.1:1", ClientID: "old-client", RefreshToken: "old-refresh", ExpiresAt: time.Now().Add(-time.Minute)}
	fresh := *stale
	fresh.AccessToken = "adns_t1_current"
	fresh.Server = server.URL
	fresh.ClientID = "new-client"
	fresh.RefreshToken = "new-refresh"
	writeCredentialFixture(t, &fresh)
	got, err := refreshIfNeeded(stale)
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != "adns_t1_successor" || got.Server != server.URL || got.ClientID != "new-client" {
		t.Fatal("incorrect successor metadata")
	}
	saved, err := readTokenFile()
	if err != nil || saved.AccessToken != got.AccessToken {
		t.Fatal("refresh not saved", err)
	}
	writeCredentialFixture(t, &savedToken{AccessToken: "gho_changed"})
	if _, err := refreshIfNeeded(stale); err == nil {
		t.Fatal("accepted reloaded legacy token")
	}
	writeCredentialFixture(t, &savedToken{AccessToken: "adns_k1_manual"})
	got, err = refreshIfNeeded(stale)
	if err != nil || got.AccessToken != "adns_k1_manual" {
		t.Fatal("did not honor new manual key", err)
	}
	os.Remove(filepath.Join(os.Getenv("HOME"), ".config", "autodns", "token.json"))
	if _, err := refreshIfNeeded(stale); err == nil {
		t.Fatal("continued after reload failure")
	}
}

func TestOAuthResponsesRequireCompleteAutoDNSTokens(t *testing.T) {
	for _, response := range []oauthTokenResponse{{}, {AccessToken: "gho_secret"}, {AccessToken: "adns_k1_manual"}, {AccessToken: "adns_t1_incomplete"}} {
		if _, pending, err := tokenFromResponse(response, "https://example.com", "client"); err == nil || pending {
			t.Fatal("accepted invalid OAuth response")
		}
	}
	if _, pending, err := tokenFromResponse(oauthTokenResponse{Error: "authorization_pending"}, "https://example.com", "client"); err != nil || !pending {
		t.Fatal("pending device authorization broken")
	}
}
