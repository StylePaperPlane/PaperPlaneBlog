package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"paperplane/core2/internal/config"
	"paperplane/core2/internal/reader"
	"paperplane/core2/internal/readerstate"
	"paperplane/core2/internal/recovery"
	"time"
)

func main() {
	e := run()
	if e != nil {
		fmt.Fprintln(os.Stderr, "reader state operation failed; inspect private configuration and checkpoint status")
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) != 2 || (os.Args[1] != "--init" && os.Args[1] != "--status") {
		return fmt.Errorf("explicit --init or --status required")
	}
	c, e := config.FromEnv()
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	options := readerstate.Options{Durable: c.Environment == "production", CheckpointPath: c.CrawlCheckpointPath}
	if os.Args[1] == "--status" {
		store, err := readerstate.Open(ctx, c.CrawlRedisURL, reader.StateIdentity(c.CrawlSecret, reader.DefaultPolicy()), reader.DefaultPolicy(), options)
		if err == nil {
			defer store.Close()
			err = store.Ready(ctx)
		}
		reason := "ready"
		if err != nil {
			reason = "state_unavailable"
			for _, candidate := range []error{recovery.ErrMissing, recovery.ErrInvalid, recovery.ErrMismatch, recovery.ErrUncertain} {
				if errors.Is(err, candidate) {
					reason = candidate.Error()
					break
				}
			}
		}
		_ = json.NewEncoder(os.Stdout).Encode(struct {
			Ready  bool   `json:"ready"`
			Reason string `json:"reason"`
		}{err == nil, reason})
		return err
	}
	if e = readerstate.Initialize(ctx, c.CrawlRedisURL, reader.StateIdentity(c.CrawlSecret, reader.DefaultPolicy()), options); e != nil {
		return e
	}
	fmt.Println("Initialized empty dedicated reader state. Existing stores are never overwritten.")
	return nil
}
