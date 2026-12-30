package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/document"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"

	"github.com/davidkalee/ai-tooling/runner/go/internal/tool"
)

const (
	// maxReplyTokens caps one reply from the model, including its reasoning.
	maxReplyTokens = 16_000

	// Past either of these, tools stop working and the model is told to write
	// up what it has. That's better than failing with nothing to show.
	maxToolTurns = 40
	maxToolBytes = 600_000 // Roughly 150,000 tokens.

	// maxTurns ends a run whose model keeps asking for tools anyway.
	maxTurns = maxToolTurns + 5
)

const limitReached = "The limit for looking things up has been reached, so this tool did not run and no tool will run again. " +
	"Write the report now from what you already have, and say what you didn't get to."

// Converser is the one Bedrock operation the loop needs.
type Converser interface {
	Converse(context.Context, *bedrockruntime.ConverseInput, ...func(*bedrockruntime.Options)) (*bedrockruntime.ConverseOutput, error)
}

// loop is a conversation with a model that can call tools.
type loop struct {
	client  Converser
	modelID string
	system  string
	tools   []tool.Tool
}

// run sends prompt and carries out the tool calls the model asks for, until it
// replies without asking for one. That reply is the result.
//
// Messages are only ever added, never changed. Prompt caching relies on that,
// and some models reject a conversation whose earlier turns were edited.
func (l loop) run(ctx context.Context, prompt string) (string, error) {
	messages := []types.Message{{
		Role:    types.ConversationRoleUser,
		Content: []types.ContentBlock{&types.ContentBlockMemberText{Value: prompt}},
	}}
	toolBytes := 0

	for turn := 1; turn <= maxTurns; turn++ {
		started := time.Now()
		output, err := l.client.Converse(ctx, l.request(messages))
		if err != nil {
			return "", fmt.Errorf("call %s: %w", l.modelID, err)
		}
		logTurn(turn, output, time.Since(started))

		reply, ok := output.Output.(*types.ConverseOutputMemberMessage)
		if !ok {
			return "", errors.New("the model's response has no message")
		}

		switch output.StopReason {
		case types.StopReasonEndTurn, types.StopReasonStopSequence:
			return finalText(reply.Value)
		case types.StopReasonToolUse:
		case types.StopReasonMaxTokens:
			return "", fmt.Errorf("the model's reply was cut off at %d tokens", maxReplyTokens)
		default:
			return "", fmt.Errorf("the model stopped early: %s", output.StopReason)
		}

		allowed := turn <= maxToolTurns && toolBytes < maxToolBytes
		results, size := l.callTools(ctx, reply.Value, allowed)
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if len(results) == 0 {
			return "", errors.New("the model asked for a tool without naming one")
		}
		toolBytes += size
		// All results go back together, in one message.
		messages = append(messages, reply.Value, types.Message{Role: types.ConversationRoleUser, Content: results})
	}
	return "", fmt.Errorf("no report after %d turns", maxTurns)
}

func (l loop) request(messages []types.Message) *bedrockruntime.ConverseInput {
	system := []types.SystemContentBlock{&types.SystemContentBlockMemberText{Value: l.system}}
	if usesCachePoints(l.modelID) {
		// Each turn resends the whole conversation. These markers let the model
		// reread the part it has already seen at a fraction of the price.
		cachePoint := types.CachePointBlock{Type: types.CachePointTypeDefault}
		system = append(system, &types.SystemContentBlockMemberCachePoint{Value: cachePoint})

		messages = slices.Clone(messages)
		last := &messages[len(messages)-1]
		last.Content = append(slices.Clone(last.Content), &types.ContentBlockMemberCachePoint{Value: cachePoint})
	}

	tools := make([]types.Tool, len(l.tools))
	for i, t := range l.tools {
		tools[i] = &types.ToolMemberToolSpec{Value: types.ToolSpecification{
			Name:        aws.String(t.Name),
			Description: aws.String(t.Description),
			InputSchema: &types.ToolInputSchemaMemberJson{Value: document.NewLazyDocument(t.Schema)},
		}}
	}
	return &bedrockruntime.ConverseInput{
		ModelId:         aws.String(l.modelID),
		System:          system,
		Messages:        messages,
		ToolConfig:      &types.ToolConfiguration{Tools: tools},
		InferenceConfig: &types.InferenceConfiguration{MaxTokens: aws.Int32(maxReplyTokens)},
	}
}

// usesCachePoints reports whether a model needs cache markers. Claude caches
// nothing without them. Converse doesn't support them for OpenAI's models,
// which cache on their own.
func usesCachePoints(modelID string) bool {
	return strings.Contains(modelID, "anthropic.claude")
}

// callTools answers every tool call in a message. It also returns the size of
// what the tools returned.
func (l loop) callTools(ctx context.Context, message types.Message, allowed bool) (results []types.ContentBlock, size int) {
	for _, block := range message.Content {
		call, ok := block.(*types.ContentBlockMemberToolUse)
		if !ok {
			continue
		}
		name := aws.ToString(call.Value.Name)
		started := time.Now()

		status := types.ToolResultStatusSuccess
		text, err := limitReached, error(nil)
		if allowed {
			text, err = l.callTool(ctx, name, call.Value.Input)
		} else {
			status = types.ToolResultStatusError
		}
		if err != nil {
			// The model can often fix the call itself, such as a wrong path.
			status, text = types.ToolResultStatusError, err.Error()
		}
		if text == "" {
			text = "(no output)"
		}
		size += len(text)
		slog.Info("tool called", "tool", name, "status", status, "bytes", len(text), "ms", time.Since(started).Milliseconds())

		results = append(results, &types.ContentBlockMemberToolResult{Value: types.ToolResultBlock{
			ToolUseId: call.Value.ToolUseId,
			Status:    status,
			Content:   []types.ToolResultContentBlock{&types.ToolResultContentBlockMemberText{Value: text}},
		}})
	}
	return results, size
}

func (l loop) callTool(ctx context.Context, name string, input document.Interface) (string, error) {
	i := slices.IndexFunc(l.tools, func(t tool.Tool) bool { return t.Name == name })
	if i < 0 {
		return "", fmt.Errorf("there is no tool named %q", name)
	}
	arguments := json.RawMessage("{}")
	if input != nil {
		encoded, err := input.MarshalSmithyDocument()
		if err != nil {
			return "", fmt.Errorf("invalid arguments: %w", err)
		}
		arguments = encoded
	}
	return l.tools[i].Run(ctx, arguments)
}

func finalText(message types.Message) (string, error) {
	var text strings.Builder
	for _, block := range message.Content {
		if part, ok := block.(*types.ContentBlockMemberText); ok {
			text.WriteString(part.Value)
		}
	}
	if result := strings.TrimSpace(text.String()); result != "" {
		return result, nil
	}
	return "", errors.New("the model finished without writing anything")
}

func logTurn(turn int, output *bedrockruntime.ConverseOutput, took time.Duration) {
	var usage types.TokenUsage
	if output.Usage != nil {
		usage = *output.Usage
	}
	slog.Info("model replied",
		"turn", turn,
		"stop_reason", output.StopReason,
		"input_tokens", aws.ToInt32(usage.InputTokens),
		"cache_read_tokens", aws.ToInt32(usage.CacheReadInputTokens),
		"cache_write_tokens", aws.ToInt32(usage.CacheWriteInputTokens),
		"output_tokens", aws.ToInt32(usage.OutputTokens),
		"ms", took.Milliseconds(),
	)
}
