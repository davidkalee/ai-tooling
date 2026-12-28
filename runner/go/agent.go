package main

import (
	"context"
	"log/slog"
)

// runAgent runs a skill against repo. It's a placeholder for now: cloning the
// repo, the agent loop, and sending the email come next.
func runAgent(ctx context.Context, repo Repo) error {
	slog.WarnContext(ctx, "agent not implemented yet; nothing was run", "repo", repo.String())
	return nil
}
