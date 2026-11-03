package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCreateCommand(t *testing.T) {
	for _, status := range []int{201, 409} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "POST" || r.URL.Path != "/api/v1/domains" || r.Header.Get("Authorization") != "Bearer test-token" {
					t.Error("wrong request", r)
				}
				var body map[string]string
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["name"] != "example.com" {
					t.Error("wrong body", body, err)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				if status == 201 {
					_, _ = w.Write([]byte(`{"ID":"d1","Name":"example.com"}`))
				} else {
					_, _ = w.Write([]byte(`{"error":"owned domain allowance reached"}`))
				}
			}))
			defer srv.Close()
			var out bytes.Buffer
			err := createCommand(context.Background(), []string{"example.com.", "--api-url", srv.URL}, &out, func() (*savedToken, error) { return &savedToken{AccessToken: "test-token"}, nil })
			if calls != 1 || (err == nil) != (status == 201) {
				t.Fatal(calls, err)
			}
			if status == 201 && !strings.Contains(out.String(), "Created domain example.com (d1)") {
				t.Fatal(out.String())
			}
			if status == 409 && !strings.Contains(err.Error(), "allowance reached") {
				t.Fatal(err)
			}
		})
	}
	for _, args := range [][]string{nil, {"--api-url"}, {"--api-url="}, {"a.example", "b.example"}, {"--bad"}} {
		err := createCommand(context.Background(), args, &bytes.Buffer{}, func() (*savedToken, error) { t.Fatal("credentials read for invalid input"); return nil, nil })
		if err == nil {
			t.Fatal("expected argument error", args)
		}
	}
}

func TestPostZoneExplicitTargetAndModes(t *testing.T) {
	for _, mode := range []string{"replace", "merge"} {
		for _, dry := range []bool{false, true} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/domains/d1/import" || r.URL.Query().Get("mode") != mode || (r.URL.Query().Get("dry_run") == "1") != dry {
					t.Error("wrong import request", r.URL)
				}
				if r.Header.Get("Authorization") != "Bearer token" {
					t.Error("missing credentials")
				}
				_, _ = w.Write([]byte(`{"Domain":{"ID":"d1","Name":"example.com"},"Changes":{}}`))
			}))
			_, err := postZone(context.Background(), srv.URL, "token", "d1", []byte("zone"), dry, mode)
			srv.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}
