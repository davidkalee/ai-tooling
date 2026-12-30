package gitrepo

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Name is a repo's path on its host, written "owner/name". On GitLab it can be
// longer, such as "group/subgroup/name".
//
// The value ends up in a git command and a URL, so only plain characters get
// through.
type Name struct {
	path string
}

// ErrInvalidName reports a name that isn't "owner/name".
var ErrInvalidName = errors.New(`repo must look like "owner/name"`)

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_.-]*(/[A-Za-z0-9_.][A-Za-z0-9_.-]*)+$`)

// ParseName checks that value is a repo name.
func ParseName(value string) (Name, error) {
	parts := strings.Split(value, "/")
	if !namePattern.MatchString(value) || slices.Contains(parts, ".") || slices.Contains(parts, "..") {
		return Name{}, ErrInvalidName
	}
	return Name{path: value}, nil
}

func (n Name) String() string { return n.path }

func (n Name) MarshalText() ([]byte, error) { return []byte(n.path), nil }

func (n *Name) UnmarshalText(text []byte) (err error) {
	*n, err = ParseName(string(text))
	return err
}
