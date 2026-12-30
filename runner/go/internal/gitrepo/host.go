package gitrepo

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Host is a service that repos are cloned from.
type Host struct {
	// URL is where its repos live, such as "https://github.com".
	URL string
	// TokenUser is the username it expects when the password is a token.
	TokenUser string
}

var hosts = map[string]Host{
	"github.com": {URL: "https://github.com", TokenUser: "x-access-token"},
	// GitLab accepts any username with a token.
	"gitlab.com":    {URL: "https://gitlab.com", TokenUser: "oauth2"},
	"bitbucket.org": {URL: "https://bitbucket.org", TokenUser: "x-token-auth"},
}

// LookupHost finds a supported host by its domain.
func LookupHost(domain string) (Host, error) {
	host, ok := hosts[domain]
	if !ok {
		supported := strings.Join(slices.Sorted(maps.Keys(hosts)), ", ")
		return Host{}, fmt.Errorf("%q is not supported; use one of: %s", domain, supported)
	}
	return host, nil
}
