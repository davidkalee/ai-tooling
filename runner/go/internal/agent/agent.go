// Package agent runs a skill against a repo.
package agent

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/davidkalee/ai-tooling/runner/go/internal/gitrepo"
)

// jobTimeout covers a whole run: the clone, every model call, and every tool.
const jobTimeout = 30 * time.Minute

// Agent runs one skill with one model.
type Agent struct {
	Cloner gitrepo.Cloner
	Client Converser
	// ModelID is a Bedrock model or inference profile ID.
	ModelID string
	Skill   string
	// Instructions is the system prompt, from LoadInstructions.
	Instructions string
	// Send delivers a Markdown report. Without it, the report goes to the logs.
	Send func(ctx context.Context, subject, report string) error
}

// Run clones repo, runs the skill against it, and delivers the report.
func (a Agent) Run(ctx context.Context, repo gitrepo.Name) error {
	ctx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()

	dir, err := os.MkdirTemp("", "repo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	clone, err := a.Cloner.Clone(ctx, repo, filepath.Join(dir, "repo.git"))
	if err != nil {
		return err
	}
	slog.Info("repo cloned", "repo", repo.String())

	prompt := fmt.Sprintf("Run the %s skill on the repo %s, from %s/%s. The time now is %s.",
		a.Skill, repo, a.Cloner.Host.URL, repo, time.Now().UTC().Format(time.RFC3339))
	report, err := loop{
		client:  a.Client,
		modelID: a.ModelID,
		system:  a.Instructions,
		tools:   clone.Tools(),
	}.run(ctx, prompt)
	if err != nil {
		return fmt.Errorf("run %s: %w", a.Skill, err)
	}
	return a.deliver(ctx, repo, report)
}

func (a Agent) deliver(ctx context.Context, repo gitrepo.Name, report string) error {
	log := slog.With("repo", repo.String(), "skill", a.Skill)
	if a.Send == nil {
		log.Info("report ready", "report", report)
		return nil
	}
	subject := fmt.Sprintf("%s: %s, %s", a.Skill, repo, time.Now().UTC().Format(time.DateOnly))
	footer := fmt.Sprintf("\n\n---\n\nWritten by an AI model (`%s`). Check the details before acting on them.\n", a.ModelID)
	if err := a.Send(ctx, subject, report+footer); err != nil {
		// The run is already paid for, so don't lose what it produced.
		log.Warn("report not sent; logging it instead", "report", report)
		return err
	}
	return nil
}
