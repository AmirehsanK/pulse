package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/AmirehsanK/pulse/internal/broker"
	"github.com/AmirehsanK/pulse/internal/target"
	"github.com/AmirehsanK/pulse/internal/worker"
)

func main() {
	concurrency := flag.Int("concurrency", 4, "maximum simultaneous jobs")
	flag.Parse()
	allowed, err := target.ParseOrigins(os.Getenv("PULSE_ALLOWED_ORIGINS"))
	if err != nil {
		log.Fatal(err)
	}
	if len(allowed) == 0 {
		log.Fatal("Set PULSE_ALLOWED_ORIGINS to trusted HTTP(S) origins")
	}
	if *concurrency < 1 {
		log.Fatal("concurrency must be positive")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("Starting Pulse worker with %d slots", *concurrency)
	w := worker.New("http://127.0.0.1:8080", allowed)
	if addr := os.Getenv("PULSE_AMQP_URL"); addr != "" {
		broker.Work(ctx, addr, *concurrency, w.Probe)
		return
	}
	w.Run(ctx, *concurrency)
}
