// Command runner runs this repo's agent skills behind the HTTP contract that
// Amazon Bedrock AgentCore Runtime expects.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"

	"github.com/davidkalee/ai-tooling/runner/go/internal/agent"
	"github.com/davidkalee/ai-tooling/runner/go/internal/email"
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

	runner, err := newAgent(ctx)
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Addr:              address,
		Handler:           server.NewHandler(ctx, runner.Run),
		ReadHeaderTimeout: 10 * time.Second,
	}

	failed := make(chan error, 1)
	go func() { failed <- httpServer.ListenAndServe() }()
	slog.Info("starting", "address", address, "skill", runner.Skill, "model", runner.ModelID, "git_host", runner.Cloner.Host.URL, "email", runner.Send != nil)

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

// newAgent reads the settings. Each deployment runs one skill with one model,
// and a missing one of those stops the program instead of using a default.
func newAgent(ctx context.Context) (agent.Agent, error) {
	skill, err := requireEnv("SKILL")
	if err != nil {
		return agent.Agent{}, err
	}
	modelID, err := requireEnv("MODEL_ID")
	if err != nil {
		return agent.Agent{}, err
	}
	host, err := gitrepo.LookupHost(cmp.Or(os.Getenv("GIT_HOST"), "github.com"))
	if err != nil {
		return agent.Agent{}, fmt.Errorf("GIT_HOST: %w", err)
	}
	// The container starts in the folder that holds CLAUDE.md and the skills.
	instructions, err := agent.LoadInstructions(os.DirFS("."), skill)
	if err != nil {
		return agent.Agent{}, fmt.Errorf("load skill: %w", err)
	}

	// Credentials come from the runtime's IAM role, or from the usual AWS
	// settings when running locally.
	awsConfig, err := config.LoadDefaultConfig(ctx, config.WithRetryMaxAttempts(5))
	if err != nil {
		return agent.Agent{}, fmt.Errorf("load AWS settings: %w", err)
	}
	if awsConfig.Region == "" {
		return agent.Agent{}, errors.New("AWS_REGION is not set")
	}

	send, err := newSend(awsConfig, host)
	if err != nil {
		return agent.Agent{}, err
	}

	return agent.Agent{
		Cloner:       gitrepo.Cloner{Host: host, Token: os.Getenv("GIT_TOKEN")},
		Client:       bedrockruntime.NewFromConfig(awsConfig),
		ModelID:      modelID,
		Skill:        skill,
		Instructions: instructions,
		Send:         send,
	}, nil
}

// newSend returns nil if no email settings are given, which leaves reports in
// the logs. Setting only one of the two is a mistake.
func newSend(awsConfig aws.Config, host gitrepo.Host) (func(context.Context, string, string) error, error) {
	from, to := os.Getenv("EMAIL_FROM"), os.Getenv("EMAIL_TO")
	if from == "" && to == "" {
		return nil, nil
	}
	sender, err := email.NewSender(sesv2.NewFromConfig(awsConfig), from, to, host.URL+"/")
	if err != nil {
		return nil, fmt.Errorf("EMAIL_FROM and EMAIL_TO: %w", err)
	}
	return sender.Send, nil
}

func requireEnv(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("%s is not set", name)
	}
	return value, nil
}
