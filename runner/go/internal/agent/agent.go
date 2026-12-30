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
}

// Run clones repo, runs the skill against it, and logs the report. Sending it
// by email comes next.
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

	prompt := fmt.Sprintf("Run the %s skill on the GitHub repo %s. The time now is %s.",
		a.Skill, repo, time.Now().UTC().Format(time.RFC3339))
	report, err := loop{
		client:  a.Client,
		modelID: a.ModelID,
		system:  a.Instructions,
		tools:   clone.Tools(),
	}.run(ctx, prompt)
	if err != nil {
		return fmt.Errorf("run %s: %w", a.Skill, err)
	}
	slog.Info("report ready", "repo", repo.String(), "skill", a.Skill, "report", report)
	return nil
}
