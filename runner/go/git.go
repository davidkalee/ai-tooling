package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	cloneTimeout = 10 * time.Minute
	gitTimeout   = time.Minute
)

// cloner makes the local copy of a repo that the agent's tools read.
type cloner struct {
	// baseURL is where repos live, such as "https://github.com".
	baseURL string
	// token gives read access to private repos. It may be empty.
	token string
}

// clone downloads repo's whole history into dir. With nothing left to fetch,
// the tools need neither the network nor the token. The clone is bare: no
// files are checked out, so nothing in the repo can be run by accident.
func (c cloner) clone(ctx context.Context, repo Repo, dir string) (gitRepo, error) {
	ctx, cancel := context.WithTimeout(ctx, cloneTimeout)
	defer cancel()

	scheme, _, _ := strings.Cut(c.baseURL, "://")
	env := []string{"GIT_ALLOW_PROTOCOL=" + scheme}
	if c.token != "" {
		// Passed in the environment, so the token shows up in neither the
		// process list nor the clone's config file.
		credentials := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + c.token))
		env = append(env,
			"GIT_CONFIG_COUNT=1",
			"GIT_CONFIG_KEY_0=http."+c.baseURL+"/.extraHeader",
			"GIT_CONFIG_VALUE_0=Authorization: Basic "+credentials,
		)
	}

	url := c.baseURL + "/" + repo.String() + ".git"
	if _, _, err := runGit(ctx, env, maxToolOutput, "clone", "--quiet", "--bare", "--", url, dir); err != nil {
		// GitHub asks for a login in all of these cases, to avoid revealing
		// which private repos exist.
		if strings.Contains(err.Error(), "could not read Username") {
			err = errors.New("the repo doesn't exist, or it's private and GITHUB_TOKEN is missing, expired, or can't read it")
		}
		return gitRepo{}, fmt.Errorf("clone %s: %w", repo, err)
	}
	return gitRepo{dir: dir}, nil
}

// gitRepo is a bare clone on local disk.
type gitRepo struct {
	dir string
}

// git runs a git command in the repo. It returns at most limit bytes of output
// and whether there was more.
func (r gitRepo) git(ctx context.Context, limit int, args ...string) (output string, truncated bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	return runGit(ctx, nil, limit, append([]string{"--git-dir=" + r.dir, "-c", "core.quotePath=false"}, args...)...)
}

func runGit(ctx context.Context, env []string, limit int, args ...string) (output string, truncated bool, err error) {
	stdout := &limitedBuffer{limit: limit}
	var stderr bytes.Buffer

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Stdout = stdout
	cmd.Stderr = &stderr
	// Don't wait forever on a helper process that outlives a cancelled git.
	cmd.WaitDelay = 5 * time.Second
	// A fixed environment: no personal git config, no prompts, and nothing
	// secret for git to inherit.
	cmd.Env = append([]string{
		"PATH=" + os.Getenv("PATH"),
		"LC_ALL=C",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_LITERAL_PATHSPECS=1",
	}, env...)

	err = cmd.Run()
	switch {
	case ctx.Err() != nil:
		return "", false, fmt.Errorf("git stopped: %w", ctx.Err())
	case stdout.truncated:
		// Git fails when its output is cut off, which is expected here.
		return stdout.String(), true, nil
	case err != nil && stderr.Len() > 0:
		return "", false, errors.New(strings.TrimSpace(stderr.String()))
	case err != nil:
		return "", false, err
	}
	return stdout.String(), false, nil
}

var errOutputLimit = errors.New("output limit reached")

// limitedBuffer keeps the first limit bytes, then fails the write so that the
// command producing them stops.
type limitedBuffer struct {
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.limit - b.buffer.Len(); len(p) > room {
		b.buffer.Write(p[:room])
		b.truncated = true
		return room, errOutputLimit
	}
	return b.buffer.Write(p)
}

func (b *limitedBuffer) String() string { return b.buffer.String() }
