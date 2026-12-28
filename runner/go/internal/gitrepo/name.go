package gitrepo

import (
	"errors"
	"regexp"
)

// Name is a GitHub repository, written "owner/name".
//
// The value ends up in a git command and a file path, so only the characters
// GitHub itself allows get through.
type Name struct {
	owner, name string
}

// ErrInvalidName reports a name that isn't "owner/name".
var ErrInvalidName = errors.New(`repo must look like "owner/name"`)

var namePattern = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]*)/([A-Za-z0-9_.][A-Za-z0-9_.-]*)$`)

// ParseName checks value and splits it into its parts.
func ParseName(value string) (Name, error) {
	match := namePattern.FindStringSubmatch(value)
	if match == nil || match[2] == "." || match[2] == ".." {
		return Name{}, ErrInvalidName
	}
	return Name{owner: match[1], name: match[2]}, nil
}

func (n Name) String() string { return n.owner + "/" + n.name }

func (n Name) MarshalText() ([]byte, error) { return []byte(n.String()), nil }

func (n *Name) UnmarshalText(text []byte) (err error) {
	*n, err = ParseName(string(text))
	return err
}
