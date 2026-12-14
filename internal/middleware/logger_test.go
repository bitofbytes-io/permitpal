package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	chimw "github.com/go-chi/chi/v5/middleware"
)

func TestLoggerAccessLog(t *testing.T) {
	for _, tt := range []struct {
		name, method, path string
		status             int
		body, level        string
	}{
		{"written success", http.MethodGet, "/health", http.StatusOK, "ok", "DEBUG"},
		{"unwritten success", http.MethodGet, "/health", http.StatusOK, "", "DEBUG"},
		{"client error", http.MethodPost, "/requirements/7", http.StatusBadRequest, "nope\n", "WARN"},
		{"server error", http.MethodPost, "/requirements/7", http.StatusInternalServerError, "nope\n", "ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureLogs(t)
			handler := chimw.RequestID(Logger(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tt.body == "" {
					return
				}
				w.WriteHeader(tt.status)
				if _, err := w.Write([]byte(tt.body)); err != nil {
					t.Fatal(err)
				}
			})))
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Header.Set(chimw.RequestIDHeader, "req-test")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.status || rec.Body.String() != tt.body {
				t.Fatalf("response = %d %q, want %d %q", rec.Code, rec.Body.String(), tt.status, tt.body)
			}
			record := logRecord(t, buf)
			for key, want := range map[string]any{
				"level": tt.level, "msg": "http request", "request_id": "req-test",
				"method": tt.method, "path": tt.path,
				"status": float64(tt.status), "bytes": float64(len(tt.body)),
			} {
				if got := record[key]; got != want {
					t.Errorf("log %s = %v, want %v", key, got, want)
				}
			}
		})
	}
}

func TestLoggerOmitsQueryAndCredentials(t *testing.T) {
	const (
		path         = "/session"
		queryToken   = "query-token-9f3a"
		queryPass    = "query-password-9f3a"
		userName     = "basic-user-9f3a"
		userPassword = "userinfo-password-9f3a"
		bearer       = "header-bearer-9f3a"
		apiKey       = "header-api-key-9f3a"
		cookieValue  = "cookie-session-9f3a"
		bodyPassword = "body-password-9f3a"
	)
	buf := captureLogs(t)
	target := "http://" + userName + ":" + userPassword + "@permitpal.example" + path + "?token=" + queryToken + "&password=" + queryPass
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader("password="+bodyPassword))
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("X-Api-Key", apiKey)
	req.AddCookie(&http.Cookie{Name: "session", Value: cookieValue})
	if req.URL.Path != path || req.URL.RawQuery == "" || req.URL.User == nil {
		t.Fatalf("fixture lost path, query, or userinfo: %#v", req.URL)
	}
	rec := httptest.NewRecorder()

	Logger(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	record := logRecord(t, buf)
	if record["path"] != path || record["status"] != float64(http.StatusNoContent) || record["level"] != "DEBUG" {
		t.Fatalf("unexpected access log: %v", record)
	}

	logs := buf.String()
	for _, secret := range []string{
		queryToken,
		queryPass,
		userName,
		userPassword,
		bearer,
		apiKey,
		cookieValue,
		bodyPassword,
		"token=",
		"password=",
		"Bearer ",
		"?",
	} {
		if strings.Contains(logs, secret) {
			t.Errorf("log contains %q: %s", secret, logs)
		}
	}
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buf
}

func logRecord(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var record map[string]any
	if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
		t.Fatalf("expected one JSON log record: %v", err)
	}
	raw, _ := record["duration"].(string)
	if duration, err := time.ParseDuration(raw); err != nil || duration < 0 {
		t.Fatalf("invalid log duration: %v", record["duration"])
	}
	return record
}
