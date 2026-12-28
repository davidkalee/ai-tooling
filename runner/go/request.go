package main

import (
	"encoding/json"
	"errors"
	"io"
	"regexp"
)

// Invocation is the body of POST /invocations.
type Invocation struct {
	Repo Repo `json:"repo"`
}

// Repo is a GitHub repository, written "owner/name".
//
// The value ends up in a git command and a file path, so only the characters
// GitHub itself allows get through.
type Repo struct {
	owner, name string
}

var (
	repoPattern = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]*)/([A-Za-z0-9_.][A-Za-z0-9_.-]*)$`)
	errRepo     = errors.New(`repo must look like "owner/name"`)
)

func parseRepo(value string) (Repo, error) {
	match := repoPattern.FindStringSubmatch(value)
	if match == nil || match[2] == "." || match[2] == ".." {
		return Repo{}, errRepo
	}
	return Repo{owner: match[1], name: match[2]}, nil
}

func (r Repo) String() string { return r.owner + "/" + r.name }

func (r Repo) MarshalText() ([]byte, error) { return []byte(r.String()), nil }

func (r *Repo) UnmarshalText(text []byte) (err error) {
	*r, err = parseRepo(string(text))
	return err
}

func decodeInvocation(body io.Reader) (Invocation, error) {
	var invocation Invocation
	if err := decodeStrict(body, &invocation); err != nil {
		return Invocation{}, err
	}
	// A missing or null repo decodes without an error.
	if invocation.Repo == (Repo{}) {
		return Invocation{}, errRepo
	}
	return invocation, nil
}

// decodeStrict reads one JSON value and rejects unknown fields and anything
// after it.
func decodeStrict(from io.Reader, into any) error {
	decoder := json.NewDecoder(from)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("expected a single JSON object")
	}
	return nil
}
