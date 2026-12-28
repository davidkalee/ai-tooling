// Package agent runs a skill against a repo.
package agent

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/davidkalee/ai-tooling/runner/go/internal/gitrepo"
)

// Agent runs a skill against a repo.
type Agent struct {
	Cloner gitrepo.Cloner
}

// Run clones repo and gets the tools ready. The agent loop and sending the
// email come next, so no skill runs yet.
func (a Agent) Run(ctx context.Context, repo gitrepo.Name) error {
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

	slog.Warn("agent loop not implemented yet; no skill was run", "tools", len(clone.Tools()))
	return nil
}
