package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/davidkalee/ai-tooling/runner/go/internal/gitrepo"
)

const validBody = `{"repo": "octocat/hello-world"}`

func post(t *testing.T, handler http.Handler, body string) int {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest("POST", "/invocations", strings.NewReader(body)))
	return recorder.Code
}

func pingStatus(t *testing.T, handler http.Handler) string {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest("GET", "/ping", nil))
	var body struct{ Status string }
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || recorder.Code != http.StatusOK {
		t.Fatalf("GET /ping: %d %q %v", recorder.Code, recorder.Body, err)
	}
	return body.Status
}

func waitUntilHealthy(t *testing.T, handler http.Handler) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if pingStatus(t, handler) == "Healthy" {
			return
		}
	}
	t.Fatal("the job should have freed the server")
}

func TestReportsBusyOnlyWhileAJobRuns(t *testing.T) {
	finish := make(chan struct{})
	handler := NewHandler(t.Context(), func(context.Context, gitrepo.Name) error {
		<-finish
		return nil
	})

	if got := pingStatus(t, handler); got != "Healthy" {
		t.Fatalf("before the job: %s", got)
	}
	if got := post(t, handler, validBody); got != http.StatusOK {
		t.Fatalf("first request: %d", got)
	}
	if got := pingStatus(t, handler); got != "HealthyBusy" {
		t.Fatalf("during the job: %s", got)
	}
	if got := post(t, handler, validBody); got != http.StatusConflict {
		t.Fatalf("second request: %d", got)
	}

	close(finish)
	waitUntilHealthy(t, handler)
	if got := post(t, handler, validBody); got != http.StatusOK {
		t.Fatalf("request after the job: %d", got)
	}
}

func TestAFailedJobFreesTheServer(t *testing.T) {
	for name, job := range map[string]Job{
		"error": func(context.Context, gitrepo.Name) error { return errors.New("expected in this test") },
		"panic": func(context.Context, gitrepo.Name) error { panic("expected in this test") },
	} {
		t.Run(name, func(t *testing.T) {
			handler := NewHandler(t.Context(), job)
			if got := post(t, handler, validBody); got != http.StatusOK {
				t.Fatalf("status %d", got)
			}
			waitUntilHealthy(t, handler)
		})
	}
}

func TestABadRequestStartsNoJob(t *testing.T) {
	handler := NewHandler(t.Context(), func(context.Context, gitrepo.Name) error {
		t.Error("the job ran")
		return nil
	})
	tooLong := `{"repo": "` + strings.Repeat("a", maxBodyBytes) + `/n"}`
	for _, body := range []string{`{}`, tooLong} {
		if got := post(t, handler, body); got != http.StatusBadRequest {
			t.Errorf("status %d", got)
		}
	}
	if got := pingStatus(t, handler); got != "Healthy" {
		t.Errorf("status %s", got)
	}
}
