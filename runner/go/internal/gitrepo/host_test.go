package gitrepo

import (
	"strings"
	"testing"
)

func TestLookupHost(t *testing.T) {
	for domain, want := range map[string]Host{
		"github.com":    {"https://github.com", "x-access-token"},
		"gitlab.com":    {"https://gitlab.com", "oauth2"},
		"bitbucket.org": {"https://bitbucket.org", "x-token-auth"},
	} {
		if got, err := LookupHost(domain); err != nil || got != want {
			t.Errorf("LookupHost(%q) = %v, %v", domain, got, err)
		}
	}
	for _, domain := range []string{"", "gitlab", "https://gitlab.com", "evil.example"} {
		if _, err := LookupHost(domain); err == nil || !strings.Contains(err.Error(), "bitbucket.org, github.com, gitlab.com") {
			t.Errorf("LookupHost(%q): err = %v", domain, err)
		}
	}
}
