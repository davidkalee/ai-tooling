package gitrepo

import "testing"

func TestParseNameAcceptsGitHubNames(t *testing.T) {
	for _, value := range []string{"octocat/hello-world", "a-b/c_d.rs", "o/.github"} {
		name, err := ParseName(value)
		if err != nil || name.String() != value {
			t.Errorf("ParseName(%q) = %v, %v", value, name, err)
		}
	}
}

func TestParseNameRejectsAnythingElse(t *testing.T) {
	for _, value := range []string{
		"", "name-only", "/name", "owner/", "owner/.", "owner/..", "owner/a/b",
		"owner/name;ls", "owner/na me", "owner/name\n", "--upload-pack=x/name",
		"owner/--name", "https://github.com/owner/name",
	} {
		if name, err := ParseName(value); err == nil {
			t.Errorf("ParseName(%q) = %v, want an error", value, name)
		}
	}
}
