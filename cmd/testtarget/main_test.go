package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestModes(t *testing.T) {
	s := httptest.NewServer(handler())
	defer s.Close()
	for _, tc := range []struct {
		mode   string
		status int
	}{{"", 200}, {"fail", 503}, {"timeout", 0}, {"ok", 200}} {
		if tc.mode != "" {
			req, err := http.NewRequest("PUT", s.URL+"/mode/"+tc.mode, nil)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := s.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != 204 {
				t.Fatalf("mode %s returned %d", tc.mode, resp.StatusCode)
			}
		}
		ready, err := s.Client().Get(s.URL + "/ready")
		if err != nil {
			t.Fatal(err)
		}
		ready.Body.Close()
		if ready.StatusCode != http.StatusOK {
			t.Fatalf("readiness in mode %s returned %d", tc.mode, ready.StatusCode)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
		req, _ := http.NewRequestWithContext(ctx, "GET", s.URL+"/health", nil)
		resp, err := s.Client().Do(req)
		cancel()
		if resp != nil {
			resp.Body.Close()
		}
		if tc.status == 0 && errors.Is(err, context.DeadlineExceeded) {
			continue
		}
		if err != nil || resp.StatusCode != tc.status {
			t.Fatalf("mode %s got %v, %v", tc.mode, resp, err)
		}
	}
}
