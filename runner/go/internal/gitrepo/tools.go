package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/davidkalee/ai-tooling/runner/go/internal/tool"
)

const (
	// maxToolOutput caps one tool result, so a huge diff can't fill the
	// model's context or run up the bill. It's roughly 10,000 tokens.
	maxToolOutput = 40_000
	// maxFileSize is the largest file read_file will load to find a line range.
	maxFileSize = 10 << 20

	defaultCommits = 50
	maxCommits     = 200
	maxBranches    = 200

	// emptyTree is git's fixed ID for a tree with no files.
	emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
)

// Tools returns the read-only tools for this repo.
func (r Repo) Tools() []tool.Tool {
	path := tool.Property("string", "Only include this file or directory, e.g. \"src/api\".")
	statOnly := tool.Property("boolean", "List changed files and line counts without the diff itself.")

	return []tool.Tool{
		tool.New("git_branches",
			"List branches, newest first, with how many commits each is ahead of and behind the default branch. "+
				"A branch that is 0 ahead is fully merged.",
			map[string]any{}, nil, r.branches),
		tool.New("git_log",
			"List commits, newest first, with dates, author, subject, and size. Says how many match in total.",
			map[string]any{
				"ref":          tool.Property("string", "Branch, tag, or commit to list from. Default: the default branch."),
				"exclude_ref":  tool.Property("string", "Leave out commits reachable from this ref, e.g. to list only a branch's own commits."),
				"since":        tool.Property("string", "Only commits at or after this time, e.g. \"2026-01-24T00:00:00Z\"."),
				"until":        tool.Property("string", "Only commits at or before this time, in the same format."),
				"path":         path,
				"no_merges":    tool.Property("boolean", "Leave out merge commits."),
				"first_parent": tool.Property("boolean", "Follow only the first parent of merges, to list what landed on the branch directly."),
				"limit":        tool.Property("integer", fmt.Sprintf("Most commits to list. Default %d, maximum %d.", defaultCommits, maxCommits)),
			}, nil, r.log),
		tool.New("git_show",
			"Show one commit: its full message, changed files, and diff. A merge is compared with its first parent.",
			map[string]any{
				"commit":    tool.Property("string", "The commit to show."),
				"path":      path,
				"stat_only": statOnly,
			}, []string{"commit"}, r.show),
		tool.New("git_diff",
			"Compare two points in history and show the net change.",
			map[string]any{
				"from":      tool.Property("string", "The older commit, branch, or tag. Leave out to compare with an empty repo."),
				"to":        tool.Property("string", "The newer one. Default: the default branch."),
				"path":      path,
				"stat_only": statOnly,
			}, nil, r.diff),
		tool.New("read_file",
			"Read a file as it was at a given commit. For a directory, lists what's in it.",
			map[string]any{
				"path":       tool.Property("string", "Path from the repo root. Leave out to list the root."),
				"ref":        tool.Property("string", "Branch, tag, or commit to read from. Default: the default branch."),
				"start_line": tool.Property("integer", "First line to return, counting from 1."),
				"line_count": tool.Property("integer", "How many lines to return. Default: the rest of the file."),
			}, nil, r.readFile),
	}
}

func (r Repo) branches(ctx context.Context, _ struct{}) (string, error) {
	head, _, err := r.git(ctx, maxToolOutput, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return "", err
	}
	list, truncated, err := r.git(ctx, maxToolOutput, "for-each-ref",
		"--sort=-committerdate", fmt.Sprintf("--count=%d", maxBranches),
		"--format=%(refname:short) | last commit %(committerdate:iso-strict) | ahead, behind: %(ahead-behind:HEAD)",
		"refs/heads")
	if err != nil {
		return "", err
	}
	header := fmt.Sprintf("Default branch: %s. At most %d are listed.\n", strings.TrimSpace(head), maxBranches)
	return header + finish(list, truncated), nil
}

type logArgs struct {
	Ref         string `json:"ref"`
	ExcludeRef  string `json:"exclude_ref"`
	Since       string `json:"since"`
	Until       string `json:"until"`
	Path        string `json:"path"`
	NoMerges    bool   `json:"no_merges"`
	FirstParent bool   `json:"first_parent"`
	Limit       int    `json:"limit"`
}

func (r Repo) log(ctx context.Context, args logArgs) (string, error) {
	var filter []string
	// --since stops at the first old commit; this one checks every commit, so
	// it copes with dates that are out of order.
	for flag, value := range map[string]string{"--since-as-filter=": args.Since, "--until=": args.Until} {
		if value == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return "", fmt.Errorf("%q is not a time like 2026-01-24T00:00:00Z", value)
		}
		filter = append(filter, flag+parsed.UTC().Format(time.RFC3339))
	}
	if args.NoMerges {
		filter = append(filter, "--no-merges")
	}
	if args.FirstParent {
		filter = append(filter, "--first-parent")
	}

	commit, err := r.resolve(ctx, args.Ref)
	if err != nil {
		return "", err
	}
	filter = append(filter, commit)
	if args.ExcludeRef != "" {
		excluded, err := r.resolve(ctx, args.ExcludeRef)
		if err != nil {
			return "", err
		}
		filter = append(filter, "^"+excluded)
	}
	filter = append(filter, pathspec(args.Path)...)

	count, _, err := r.git(ctx, maxToolOutput, append([]string{"rev-list", "--count"}, filter...)...)
	if err != nil {
		return "", err
	}
	limit := defaultCommits
	if args.Limit > 0 {
		limit = min(args.Limit, maxCommits)
	}
	// Author names only: email addresses don't belong in a report.
	list, truncated, err := r.git(ctx, maxToolOutput, append([]string{
		"log", "--no-color", "--shortstat", fmt.Sprintf("--max-count=%d", limit),
		"--format=%h | committed %cI | authored %aI | %an | %s",
	}, filter...)...)
	if err != nil {
		return "", err
	}
	header := fmt.Sprintf("%s commits match. At most %d are listed.\n", strings.TrimSpace(count), limit)
	return header + finish(list, truncated), nil
}

type showArgs struct {
	Commit   string `json:"commit"`
	Path     string `json:"path"`
	StatOnly bool   `json:"stat_only"`
}

func (r Repo) show(ctx context.Context, args showArgs) (string, error) {
	if args.Commit == "" {
		return "", errors.New("commit is required")
	}
	commit, err := r.resolve(ctx, args.Commit)
	if err != nil {
		return "", err
	}
	command := append([]string{
		"show", "--diff-merges=first-parent",
		"--format=commit %H%nauthor: %an%nauthored: %aI%ncommitted: %cI%n%n%B",
	}, diffFlags(args.StatOnly)...)
	output, truncated, err := r.git(ctx, maxToolOutput, append(append(command, commit), pathspec(args.Path)...)...)
	if err != nil {
		return "", err
	}
	return finish(output, truncated), nil
}

type diffArgs struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Path     string `json:"path"`
	StatOnly bool   `json:"stat_only"`
}

func (r Repo) diff(ctx context.Context, args diffArgs) (string, error) {
	from := emptyTree
	if args.From != "" {
		var err error
		if from, err = r.resolve(ctx, args.From); err != nil {
			return "", err
		}
	}
	to, err := r.resolve(ctx, args.To)
	if err != nil {
		return "", err
	}
	command := append([]string{"diff"}, diffFlags(args.StatOnly)...)
	output, truncated, err := r.git(ctx, maxToolOutput, append(append(command, from, to), pathspec(args.Path)...)...)
	if err != nil {
		return "", err
	}
	if output == "" {
		return "No differences.", nil
	}
	return finish(output, truncated), nil
}

type readFileArgs struct {
	Path      string `json:"path"`
	Ref       string `json:"ref"`
	StartLine int    `json:"start_line"`
	LineCount int    `json:"line_count"`
}

func (r Repo) readFile(ctx context.Context, args readFileArgs) (string, error) {
	commit, err := r.resolve(ctx, args.Ref)
	if err != nil {
		return "", err
	}
	// Read from git's own storage, so a path can't reach the container's files.
	object := commit + ":" + strings.Trim(args.Path, "/")
	kind, _, err := r.git(ctx, maxToolOutput, "cat-file", "-t", object)
	if err != nil {
		return "", err
	}
	switch strings.TrimSpace(kind) {
	case "tree":
		list, truncated, err := r.git(ctx, maxToolOutput, "ls-tree", "--format=%(objecttype) %(path)", object)
		if err != nil {
			return "", err
		}
		return finish(list, truncated), nil
	case "blob":
	default:
		return "", fmt.Errorf("%q is not a file or directory", args.Path)
	}

	content, tooBig, err := r.git(ctx, maxFileSize, "cat-file", "blob", object)
	if err != nil {
		return "", err
	}
	if strings.ContainsRune(content, 0) {
		return "This is a binary file.", nil
	}

	lines := strings.SplitAfter(content, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	total := len(lines)
	start := max(args.StartLine, 1)
	if total == 0 {
		return "This file is empty.", nil
	}
	if start > total {
		return "", fmt.Errorf("the file has only %d lines", total)
	}
	end := total
	if args.LineCount > 0 {
		end = start - 1 + min(args.LineCount, total-start+1)
	}
	text := strings.Join(lines[start-1:end], "")
	truncated := tooBig && end == total
	if len(text) > maxToolOutput {
		text, truncated = text[:maxToolOutput], true
	}
	size := fmt.Sprint(total)
	if tooBig {
		size = "more than " + size
	}
	return fmt.Sprintf("Lines %d-%d of %s:\n", start, end, size) + finish(text, truncated), nil
}

var objectID = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// resolve turns a branch, tag, or commit from the model into a commit ID. Only
// that ID goes into later commands, so a ref can't pass as an option or range.
func (r Repo) resolve(ctx context.Context, ref string) (string, error) {
	if ref == "" {
		ref = "HEAD"
	}
	output, _, err := r.git(ctx, maxToolOutput, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	id := strings.TrimSpace(output)
	if err != nil || !objectID.MatchString(id) {
		return "", fmt.Errorf("no commit found for %q", ref)
	}
	return id, nil
}

// diffFlags never lets the repo or its config choose a program to run.
func diffFlags(statOnly bool) []string {
	flags := []string{"--no-color", "--no-ext-diff", "--no-textconv", "--stat=200"}
	if !statOnly {
		flags = append(flags, "--patch")
	}
	return flags
}

func pathspec(path string) []string {
	if path == "" {
		return []string{"--"}
	}
	return []string{"--", path}
}

// finish makes output safe to send as JSON and says if some is missing.
func finish(output string, truncated bool) string {
	output = strings.ToValidUTF8(output, "\uFFFD")
	if truncated {
		output += "\n[Output cut off here. Narrow the request, e.g. with path, stat_only, or a line range.]"
	}
	return output
}
