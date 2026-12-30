package gitrepo

import "testing"

func TestParseNameAcceptsRepoNames(t *testing.T) {
	for _, value := range []string{"octocat/hello-world", "a-b/c_d.rs", "o/.github", "my_team/app", "group/sub.group/app"} {
		name, err := ParseName(value)
		if err != nil || name.String() != value {
			t.Errorf("ParseName(%q) = %v, %v", value, name, err)
		}
	}
}

func TestParseNameRejectsAnythingElse(t *testing.T) {
	for _, value := range []string{
		"", "name-only", "/name", "owner/", "owner/.", "owner/..", "../name", "group/../name",
		"owner//name", "owner/name/",
		"owner/name;ls", "owner/na me", "owner/name\n", "--upload-pack=x/name",
		"owner/--name", "group/--sub/name", "owner/name?x", "owner/name#x", "me@owner/name", "https://github.com/owner/name",
	} {
		if name, err := ParseName(value); err == nil {
			t.Errorf("ParseName(%q) = %v, want an error", value, name)
		}
	}
}
