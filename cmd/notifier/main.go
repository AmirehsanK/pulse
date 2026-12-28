package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/AmirehsanK/pulse/internal/notifier"
)

func main() {
	n, err := notifier.New("http://127.0.0.1:8080", os.Getenv("PULSE_DISCORD_WEBHOOK_URL"))
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Print("Starting Pulse notifier")
	n.Run(ctx)
}
