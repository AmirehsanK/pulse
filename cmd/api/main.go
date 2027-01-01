package main

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/AmirehsanK/pulse/internal/api"
	"github.com/AmirehsanK/pulse/internal/broker"
	"github.com/AmirehsanK/pulse/internal/postgres"
	"github.com/AmirehsanK/pulse/internal/target"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	allowed, err := target.ParseOrigins(os.Getenv("PULSE_ALLOWED_ORIGINS"))
	if err != nil {
		log.Fatal(err)
	}
	var db *pgxpool.Pool
	if password := os.Getenv("POSTGRES_PASSWORD"); password != "" {
		port := os.Getenv("PULSE_DB_PORT")
		if port == "" {
			port = "5433"
		}
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			log.Fatal("invalid PULSE_DB_PORT")
		}
		dsn := url.URL{
			Scheme:   "postgres",
			Host:     "127.0.0.1:" + port,
			Path:     "/pulse",
			User:     url.UserPassword("pulse", password),
			RawQuery: "sslmode=disable&connect_timeout=5",
		}
		db, err = pgxpool.New(context.Background(), dsn.String())
		if err != nil {
			log.Fatal("invalid PostgreSQL configuration")
		}
		defer db.Close()
		if len(allowed) == 0 {
			log.Print("No targets configured. Set PULSE_ALLOWED_ORIGINS before creating monitors.")
		}
	} else {
		log.Print("Monitor API disabled. Set POSTGRES_PASSWORD to connect to the development database.")
	}
	var handler http.Handler
	if addr := os.Getenv("PULSE_AMQP_URL"); addr != "" {
		if db == nil {
			log.Fatal("Distributed checks require PostgreSQL")
		}
		store := postgres.Store{DB: db}
		var sessions broker.Sessions
		go sessions.Schedule(context.Background(), addr, store)
		go sessions.Collect(context.Background(), addr, store)
		handler = api.NewDistributedHandler(db, allowed, sessions.Connected)
	} else {
		handler = api.NewHandler(db, allowed)
	}
	server := &http.Server{
		Addr:              "127.0.0.1:8080",
		Handler:           http.NewCrossOriginProtection().Handler(handler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
	}
	log.Printf("Starting Pulse API on http://%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
