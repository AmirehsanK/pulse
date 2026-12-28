package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/target"
)

func TestAllowedOrigins(t *testing.T) {
	for _, raw := range []string{"ftp://test.example", "https://u:p@test.example", "https://test.example/a", "http://test.example:99999", "https://test.example?query", "http://", "not a URL"} {
		if _, err := target.ParseOrigins(raw); err == nil {
			t.Errorf("accepted origin %q", raw)
		}
	}
	allowed, err := target.ParseOrigins("https://test.example, http://127.0.0.1:8081")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		url string
		ok  bool
	}{
		{"https://TEST.example/health?ready=1", true},
		{"http://127.0.0.1:8081/", true},
		{"http://test.example", false},
		{"https://test.example:8080/", false},
		{"https://test.example.invalid/", false},
		{"https://other.example@test.example", false},
		{"https://test.example/path#fragment", false},
		{"file:///tmp/file", false},
	} {
		body := `{"name":"test","url":"` + tc.url + `"}`
		apply, err := readConfig(httptest.NewRecorder(), httptest.NewRequest("POST", "/", strings.NewReader(body)), allowed)
		if err != nil {
			t.Fatal(err)
		}
		c := monitor.DefaultConfig()
		if got := apply(&c) == nil; got != tc.ok {
			t.Errorf("accepted %q = %t", tc.url, got)
		}
	}
}

func TestDatabaseDisabled(t *testing.T) {
	w := httptest.NewRecorder()
	NewHandler(nil, nil).ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/monitors", nil))
	if w.Code != 503 {
		t.Fatalf("expected 503, got %d", w.Code)
	}
}
