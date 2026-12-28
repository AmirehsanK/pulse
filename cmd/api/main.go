package main

import (
	"log"
	"net/http"
	"time"

	"github.com/AmirehsanK/pulse/internal/api"
)

func main() {
	server := &http.Server{
		Addr:              "127.0.0.1:8080",
		Handler:           api.NewHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Starting Pulse API on http://%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
