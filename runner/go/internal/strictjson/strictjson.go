// Package strictjson decodes JSON without letting mistakes slip through.
package strictjson

import (
	"encoding/json"
	"errors"
	"io"
)

// Decode reads one JSON value and rejects unknown fields and anything
// after it.
func Decode(from io.Reader, into any) error {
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
