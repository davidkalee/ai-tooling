package server

import (
	"io"

	"github.com/davidkalee/ai-tooling/runner/go/internal/gitrepo"
	"github.com/davidkalee/ai-tooling/runner/go/internal/strictjson"
)

// Invocation is the body of POST /invocations.
type Invocation struct {
	Repo gitrepo.Name `json:"repo"`
}

func decodeInvocation(body io.Reader) (Invocation, error) {
	var invocation Invocation
	if err := strictjson.Decode(body, &invocation); err != nil {
		return Invocation{}, err
	}
	// A missing or null repo decodes without an error.
	if invocation.Repo == (gitrepo.Name{}) {
		return Invocation{}, gitrepo.ErrInvalidName
	}
	return invocation, nil
}
