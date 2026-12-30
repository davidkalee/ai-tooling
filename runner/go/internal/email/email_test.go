package email

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
)

// fakeSES is a client for a local server that handles requests with handle.
func fakeSES(t *testing.T, handle http.HandlerFunc) *sesv2.Client {
	t.Helper()
	server := httptest.NewServer(handle)
	t.Cleanup(server.Close)
	return sesv2.New(sesv2.Options{
		Region:       "us-east-1",
		BaseEndpoint: aws.String(server.URL),
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: "test", SecretAccessKey: "test"}, nil
		}),
		RetryMaxAttempts: 1,
	})
}

func TestSend(t *testing.T) {
	type part struct{ Data, Charset string }
	var got struct {
		FromEmailAddress string
		Destination      map[string][]string
		Content          struct {
			Simple struct {
				Subject part
				Body    struct{ Html, Text part }
			}
		}
	}
	var path string
	client := fakeSES(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		fmt.Fprint(w, `{"MessageId":"1"}`)
	})
	sender, err := NewSender(client, "Digest <digest@example.com>", "ada@example.com, Bo <bo@example.com>", "https://gitlab.com/")
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(t.Context(), "Résumé of the week", "# Hi\n\n5 → 6 [MR](https://gitlab.com/o/r)"); err != nil {
		t.Fatal(err)
	}

	if path != "/v2/email/outbound-emails" {
		t.Errorf("path = %q", path)
	}
	if got.FromEmailAddress != `"Digest" <digest@example.com>` {
		t.Errorf("from = %q", got.FromEmailAddress)
	}
	want := map[string][]string{"ToAddresses": {"<ada@example.com>", `"Bo" <bo@example.com>`}}
	if !reflect.DeepEqual(got.Destination, want) {
		t.Errorf("destination = %v", got.Destination)
	}
	message := got.Content.Simple
	if message.Subject != (part{"Résumé of the week", "UTF-8"}) {
		t.Errorf("subject = %v", message.Subject)
	}
	if message.Body.Text != (part{"# Hi\n\n5 → 6 [MR](https://gitlab.com/o/r)", "UTF-8"}) {
		t.Errorf("text = %v", message.Body.Text)
	}
	if html := message.Body.Html; html.Charset != "UTF-8" || !strings.Contains(html.Data, "<h1>Hi</h1>") || !strings.Contains(html.Data, `5 → 6 <a href="https://gitlab.com/o/r">MR</a>`) {
		t.Errorf("html = %v", html)
	}
}

func TestSendReportsSESErrors(t *testing.T) {
	client := fakeSES(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Amzn-ErrorType", "MessageRejected")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"message":"Email address is not verified."}`)
	})
	sender, err := NewSender(client, "a@example.com", "b@example.com", "https://gitlab.com/")
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(t.Context(), "Hi", "Hi"); err == nil || !strings.Contains(err.Error(), "not verified") {
		t.Errorf("err = %v", err)
	}
}

func TestNewSenderRejectsBadAddresses(t *testing.T) {
	for _, test := range [][2]string{
		{"", "b@example.com"},
		{"a@example.com", ""},
		{"not an address", "b@example.com"},
		{"a@example.com", "b@example.com, nope"},
		{"a@example.com\r\nBcc: c@example.com", "b@example.com"},
	} {
		if _, err := NewSender(nil, test[0], test[1], "https://gitlab.com/"); err == nil {
			t.Errorf("from %q to %q: want an error", test[0], test[1])
		}
	}
}
