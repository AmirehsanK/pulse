// Command testtarget serves a controllable loopback endpoint for local checks.
package main

import (
	"log"
	"net/http"
	"sync/atomic"
	"time"
)

func handler() http.Handler {
	var mode atomic.Value
	mode.Store("ok")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("PUT /mode/{mode}", func(w http.ResponseWriter, r *http.Request) {
		switch next := r.PathValue("mode"); next {
		case "ok", "fail", "timeout":
			mode.Store(next)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "choose ok, fail or timeout", http.StatusBadRequest)
		}
	})
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load() {
		case "fail":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "timeout":
			select {
			case <-r.Context().Done():
			case <-time.After(time.Minute):
				w.WriteHeader(http.StatusGatewayTimeout)
			}
		default:
			w.WriteHeader(http.StatusOK)
		}
	})
	return http.NewCrossOriginProtection().Handler(mux)
}

func main() {
	server := &http.Server{Addr: "127.0.0.1:9000", Handler: handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Pulse test target listening on http://%s/health", server.Addr)
	log.Fatal(server.ListenAndServe())
}
