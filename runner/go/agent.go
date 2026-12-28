package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
)

// agent runs a skill against a repo.
type agent struct {
	cloner cloner
}

// run clones repo and gets the tools ready. The agent loop and sending the
// email come next, so no skill runs yet.
func (a agent) run(ctx context.Context, repo Repo) error {
	dir, err := os.MkdirTemp("", "repo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	clone, err := a.cloner.clone(ctx, repo, filepath.Join(dir, "repo.git"))
	if err != nil {
		return err
	}
	slog.Info("repo cloned", "repo", repo.String())

	slog.Warn("agent loop not implemented yet; no skill was run", "tools", len(clone.tools()))
	return nil
}
