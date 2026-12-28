// Package tool describes functions that a model can call.
package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/davidkalee/ai-tooling/runner/go/internal/strictjson"
)

// Tool is something the model can call. The model only ever fills in typed
// arguments; Run decides what they turn into.
type Tool struct {
	Name        string
	Description string
	// Schema is the JSON Schema of the arguments.
	Schema map[string]any
	Run    func(context.Context, json.RawMessage) (string, error)
}

// New makes a tool whose arguments are decoded into Args. The properties must
// match the JSON fields of Args.
func New[Args any](
	name, description string,
	properties map[string]any,
	required []string,
	run func(context.Context, Args) (string, error),
) Tool {
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return Tool{name, description, schema, func(ctx context.Context, input json.RawMessage) (string, error) {
		var args Args
		if err := strictjson.Decode(strings.NewReader(string(input)), &args); err != nil {
			return "", fmt.Errorf("invalid arguments: %w", err)
		}
		return run(ctx, args)
	}}
}

// Property is one entry in a tool's properties.
func Property(kind, description string) map[string]any {
	return map[string]any{"type": kind, "description": description}
}
