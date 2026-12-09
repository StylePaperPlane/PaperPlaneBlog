package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"paperplane/core2/internal/app"
	"paperplane/core2/internal/config"
	"paperplane/core2/internal/observe"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		bind := os.Getenv("CORE_BIND")
		if bind == "" {
			bind = "127.0.0.1:8080"
		}
		host, port, err := net.SplitHostPort(bind)
		if err != nil {
			os.Exit(1)
		}
		if host == "" || host == "0.0.0.0" {
			host = "127.0.0.1"
		}
		if host == "::" {
			host = "::1"
		}
		client := &http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/health")
		if err != nil {
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, e := config.FromEnv()
	if e != nil {
		log.Error("invalid configuration", "error", e.Error())
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if e = app.Run(ctx, cfg, log); e != nil {
		log.Error("core2 stopped", observe.ErrorFields(e)...)
		os.Exit(1)
	}
}
