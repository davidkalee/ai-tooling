package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"

	"github.com/davidkalee/ai-tooling/runner/go/internal/tool"
)

const (
	claude = "us.anthropic.claude-sonnet-5-5"
	gpt    = "us.openai.gpt-6.3-astra"
)

// sent is a request body as Bedrock receives it.
type sent struct {
	Messages   []message
	System     []map[string]any
	ToolConfig struct {
		Tools []struct{ ToolSpec map[string]any }
	}
}

type message struct {
	Role    string
	Content []map[string]any
}

// fakeBedrock is a local server that the real AWS client talks to. It gives
// the replies in order and repeats the last one.
type fakeBedrock struct {
	client   *bedrockruntime.Client
	requests []sent
	paths    []string
}

func newFakeBedrock(t *testing.T, replies ...string) *fakeBedrock {
	t.Helper()
	fake := &fakeBedrock{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request sent
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("request is not JSON: %v", err)
		}
		fake.requests = append(fake.requests, request)
		fake.paths = append(fake.paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, replies[min(len(fake.requests), len(replies))-1])
	}))
	t.Cleanup(server.Close)
	fake.client = newClient(server.URL)
	return fake
}

func newClient(address string) *bedrockruntime.Client {
	return bedrockruntime.New(bedrockruntime.Options{
		Region:       "us-east-1",
		BaseEndpoint: aws.String(address),
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: "test", SecretAccessKey: "test"}, nil
		}),
		RetryMaxAttempts: 1,
	})
}

func reply(stopReason string, blocks ...string) string {
	return fmt.Sprintf(`{"output":{"message":{"role":"assistant","content":[%s]}},"stopReason":%q,
		"usage":{"inputTokens":1,"outputTokens":1,"totalTokens":2},"metrics":{"latencyMs":1}}`,
		strings.Join(blocks, ","), stopReason)
}

func text(value string) string { return fmt.Sprintf(`{"text":%q}`, value) }

func toolUse(id, name, input string) string {
	return fmt.Sprintf(`{"toolUse":{"toolUseId":%q,"name":%q,"input":%s}}`, id, name, input)
}

// echo is a tool that repeats a word, and counts how often it ran.
func echo(ran *int) tool.Tool {
	type args struct {
		Word  string `json:"word"`
		Times int    `json:"times"`
	}
	return tool.New("echo", "Repeats a word.", map[string]any{
		"word":  tool.Property("string", "The word."),
		"times": tool.Property("integer", "How often."),
	}, []string{"word"}, func(_ context.Context, a args) (string, error) {
		*ran++
		return strings.Repeat(a.Word, a.Times), nil
	})
}

func newLoop(fake *fakeBedrock, modelID string, tools ...tool.Tool) loop {
	return loop{client: fake.client, modelID: modelID, system: "Be brief.", tools: tools}
}

// takeCachePoints removes the cache markers from a request and counts them.
func takeCachePoints(request *sent) (system, messages int) {
	take := func(blocks []map[string]any) (kept []map[string]any, count int) {
		for _, block := range blocks {
			if _, ok := block["cachePoint"]; ok {
				count++
				continue
			}
			kept = append(kept, block)
		}
		return kept, count
	}
	request.System, system = take(request.System)
	for i := range request.Messages {
		var count int
		request.Messages[i].Content, count = take(request.Messages[i].Content)
		messages += count
	}
	return system, messages
}

func TestLoopRunsToolsAndReturnsTheReport(t *testing.T) {
	// Claude hides its reasoning by default: the text is empty, and only the
	// signature carries it.
	reasoning := `{"reasoningContent":{"reasoningText":{"text":"","signature":"c2lnbmVk"}}}`
	redacted := `{"reasoningContent":{"redactedContent":"aGlkZGVu"}}`
	fake := newFakeBedrock(t,
		reply("tool_use", reasoning, redacted, text("Looking."),
			toolUse("a", "echo", `{"word":"hi","times":2}`),
			toolUse("b", "echo", `{"wrong":true}`),
			toolUse("c", "missing", `{}`)),
		reply("end_turn", text("# Report"), text("\nAll good.")),
	)
	ran := 0
	got, err := newLoop(fake, claude, echo(&ran)).run(t.Context(), "Go.")
	if err != nil {
		t.Fatal(err)
	}
	if got != "# Report\nAll good." {
		t.Errorf("report = %q", got)
	}
	if ran != 1 || len(fake.requests) != 2 {
		t.Fatalf("tool ran %d times in %d requests, want 1 in 2", ran, len(fake.requests))
	}
	if path, _ := url.PathUnescape(fake.paths[0]); path != "/model/"+claude+"/converse" {
		t.Errorf("path = %q", path)
	}

	first, second := fake.requests[0], fake.requests[1]
	for i, request := range []*sent{&first, &second} {
		if system, messages := takeCachePoints(request); system != 1 || messages != 1 {
			t.Errorf("request %d has %d system and %d message cache points, want 1 of each", i+1, system, messages)
		}
	}
	if first.System[0]["text"] != "Be brief." || first.Messages[0].Content[0]["text"] != "Go." {
		t.Errorf("first request = %+v", first)
	}
	if spec := first.ToolConfig.Tools[0].ToolSpec; spec["name"] != "echo" ||
		!strings.Contains(fmt.Sprint(spec["inputSchema"]), "additionalProperties:false") {
		t.Errorf("tool = %v", spec)
	}

	// Everything before the new messages must be the same, or nothing is cached.
	if !reflect.DeepEqual(first.Messages, second.Messages[:1]) || !reflect.DeepEqual(first.System, second.System) {
		t.Error("the second request changed the start of the conversation")
	}
	// The model's own message goes back exactly as it came.
	var original struct{ Output struct{ Message message } }
	if err := json.Unmarshal([]byte(reply("tool_use", reasoning, redacted, text("Looking."),
		toolUse("a", "echo", `{"word":"hi","times":2}`),
		toolUse("b", "echo", `{"wrong":true}`),
		toolUse("c", "missing", `{}`))), &original); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(second.Messages[1], original.Output.Message) {
		t.Errorf("sent back  %v\nwant       %v", second.Messages[1], original.Output.Message)
	}

	if len(second.Messages) != 3 || len(second.Messages[2].Content) != 3 {
		t.Fatalf("want all three results in one message, got %+v", second.Messages)
	}
	for i, want := range []struct{ id, status, text string }{
		{"a", "success", "hihi"},
		{"b", "error", "wrong"},
		{"c", "error", "no tool named"},
	} {
		result := second.Messages[2].Content[i]["toolResult"].(map[string]any)
		if result["toolUseId"] != want.id || result["status"] != want.status ||
			!strings.Contains(fmt.Sprint(result["content"]), want.text) {
			t.Errorf("result %d = %v, want %+v", i, result, want)
		}
	}
}

func TestLoopSendsNoCachePointsToOtherModels(t *testing.T) {
	fake := newFakeBedrock(t, reply("end_turn", text("Done.")))
	if _, err := newLoop(fake, gpt, echo(new(int))).run(t.Context(), "Go."); err != nil {
		t.Fatal(err)
	}
	if system, messages := takeCachePoints(&fake.requests[0]); system+messages != 0 {
		t.Errorf("sent %d cache points", system+messages)
	}
}

func TestLoopStopsRunningToolsAtTheLimit(t *testing.T) {
	small := reply("tool_use", toolUse("a", "echo", `{"word":"x","times":1}`))
	big := reply("tool_use", toolUse("a", "echo", fmt.Sprintf(`{"word":"x","times":%d}`, maxToolBytes/2)))

	t.Run("turns", func(t *testing.T) {
		fake, ran := newFakeBedrock(t, small), 0
		_, err := newLoop(fake, claude, echo(&ran)).run(t.Context(), "Go.")
		if err == nil || !strings.Contains(err.Error(), "no report") {
			t.Errorf("err = %v", err)
		}
		if ran != maxToolTurns || len(fake.requests) != maxTurns {
			t.Errorf("tool ran %d times in %d requests, want %d in %d", ran, len(fake.requests), maxToolTurns, maxTurns)
		}
	})
	t.Run("bytes", func(t *testing.T) {
		// After the refusal, the model writes up what it has.
		fake, ran := newFakeBedrock(t, big, big, big, reply("end_turn", text("Partial report."))), 0
		got, err := newLoop(fake, claude, echo(&ran)).run(t.Context(), "Go.")
		if err != nil || got != "Partial report." || ran != 2 {
			t.Errorf("got %q, %v after %d tool runs", got, err, ran)
		}
		last := fake.requests[3].Messages
		if !strings.Contains(fmt.Sprint(last[len(last)-1]), "Write the report now") {
			t.Error("the model wasn't told to write the report")
		}
	})
}

func TestLoopFailsWithoutAReport(t *testing.T) {
	for name, test := range map[string]struct{ reply, want string }{
		"cut off":         {reply("max_tokens", text("Half a rep")), "cut off"},
		"filtered":        {reply("content_filtered"), "content_filtered"},
		"unknown reason":  {reply("something_new", text("Hm.")), "something_new"},
		"empty":           {reply("end_turn"), "without writing"},
		"tool without id": {reply("tool_use", text("Hm.")), "without naming one"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := newLoop(newFakeBedrock(t, test.reply), claude, echo(new(int))).run(t.Context(), "Go.")
			if err == nil || !strings.Contains(err.Error(), test.want) || got != "" {
				t.Errorf("got %q, %v; want an error with %q", got, err, test.want)
			}
		})
	}
}

func TestLoopReportsBedrockErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Amzn-ErrorType", "AccessDeniedException")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"no access to this model"}`)
	}))
	defer server.Close()
	_, err := loop{client: newClient(server.URL), modelID: claude, tools: []tool.Tool{echo(new(int))}}.run(t.Context(), "Go.")
	if err == nil || !strings.Contains(err.Error(), "no access to this model") || !strings.Contains(err.Error(), claude) {
		t.Errorf("err = %v", err)
	}
}
