// Command runner runs this repo's agent skills behind the HTTP contract that
// Amazon Bedrock AgentCore Runtime expects.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/davidkalee/ai-tooling/runner/go/internal/agent"
	"github.com/davidkalee/ai-tooling/runner/go/internal/gitrepo"
	"github.com/davidkalee/ai-tooling/runner/go/internal/server"
)

// AgentCore Runtime calls the container on this port.
const address = ":8080"

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	digest := agent.Agent{Cloner: gitrepo.Cloner{
		BaseURL: "https://github.com",
		Token:   os.Getenv("GITHUB_TOKEN"),
	}}
	httpServer := &http.Server{
		Addr:              address,
		Handler:           server.NewHandler(ctx, digest.Run),
		ReadHeaderTimeout: 10 * time.Second,
	}

	failed := make(chan error, 1)
	go func() { failed <- httpServer.ListenAndServe() }()
	slog.Info("starting", "address", address)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutdown)
}
