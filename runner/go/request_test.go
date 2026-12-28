package main

import (
	"strings"
	"testing"
)

func TestParseRepoAcceptsGitHubNames(t *testing.T) {
	for _, value := range []string{"octocat/hello-world", "a-b/c_d.rs", "o/.github"} {
		repo, err := parseRepo(value)
		if err != nil || repo.String() != value {
			t.Errorf("parseRepo(%q) = %v, %v", value, repo, err)
		}
	}
}

func TestParseRepoRejectsAnythingElse(t *testing.T) {
	for _, value := range []string{
		"", "name-only", "/name", "owner/", "owner/.", "owner/..", "owner/a/b",
		"owner/name;ls", "owner/na me", "owner/name\n", "--upload-pack=x/name",
		"owner/--name", "https://github.com/owner/name",
	} {
		if repo, err := parseRepo(value); err == nil {
			t.Errorf("parseRepo(%q) = %v, want an error", value, repo)
		}
	}
}

func TestDecodeInvocationRejectsBadBodies(t *testing.T) {
	for _, body := range []string{
		"", "not json", "null", "{}", `{"repo": null}`, `{"repo": 1}`, `{"repo": "../etc"}`,
		`{"repo": "o/n", "extra": 1}`, `{"repo": "o/n"} {}`,
	} {
		if got, err := decodeInvocation(strings.NewReader(body)); err == nil {
			t.Errorf("decodeInvocation(%q) = %v, want an error", body, got)
		}
	}
}
