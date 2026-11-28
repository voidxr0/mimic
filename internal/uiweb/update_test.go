package uiweb

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func serveHooks(t *testing.T, hooks Hooks) *httptest.Server {
	t.Helper()
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<html></html>")}}
	srv := httptest.NewServer(handler(assets, hooks))
	t.Cleanup(srv.Close)
	return srv
}

func TestVersionRoute(t *testing.T) {
	srv := serveHooks(t, Hooks{Version: func() (any, error) {
		return struct {
			Current string `json:"current"`
			Latest  string `json:"latest"`
			Newer   bool   `json:"newer"`
		}{"v1.0.2", "v1.1.0", true}, nil
	}})

	res, err := http.Get(srv.URL + "/api/version")
	if err != nil {
		t.Fatalf("GET /api/version: %v", err)
	}
	defer res.Body.Close()

	var body struct {
		Current string `json:"current"`
		Latest  string `json:"latest"`
		Newer   bool   `json:"newer"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("version answer: %v", err)
	}
	if !body.Newer || body.Latest != "v1.1.0" || body.Current != "v1.0.2" {
		t.Fatalf("got %+v, want the hook's answer passed through", body)
	}
}

func TestVersionRouteReportsFailure(t *testing.T) {
	srv := serveHooks(t, Hooks{Version: func() (any, error) {
		return nil, errors.New("couldn't reach GitHub")
	}})

	res, err := http.Get(srv.URL + "/api/version")
	if err != nil {
		t.Fatalf("GET /api/version: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("got %d, want 502 when the check fails", res.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil || body["error"] == "" {
		t.Fatalf("got %q, want a JSON error the panel can show", body["error"])
	}
}

func TestUpdateRoute(t *testing.T) {
	var asked string
	srv := serveHooks(t, Hooks{Update: func(url string) error {
		asked = url
		return nil
	}})

	res, err := http.Post(srv.URL+"/api/update", "application/json", strings.NewReader(`{"url":"https://github.com/voidxr0/mimic/raw/v1.1.0/dist/mimic.exe"}`))
	if err != nil {
		t.Fatalf("POST /api/update: %v", err)
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(res.Body)

	if res.StatusCode != http.StatusOK {
		t.Fatalf("got %d (%s), want 200", res.StatusCode, answer)
	}
	if asked != "https://github.com/voidxr0/mimic/raw/v1.1.0/dist/mimic.exe" {
		t.Fatalf("hook got %q", asked)
	}
	if !strings.Contains(string(answer), "restarting") {
		t.Fatalf("got %s, want a restarting flag", answer)
	}
}

func TestUpdateRouteRefusesWhatItShould(t *testing.T) {
	called := false
	srv := serveHooks(t, Hooks{Update: func(string) error {
		called = true
		return nil
	}})

	// A GET must not start a download.
	res, err := http.Get(srv.URL + "/api/update")
	if err != nil {
		t.Fatalf("GET /api/update: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET answered %d, want 405", res.StatusCode)
	}

	// A cross-origin form post (no JSON content type) must not either.
	res, err = http.Post(srv.URL+"/api/update", "text/plain", strings.NewReader(`{"url":"x"}`))
	if err != nil {
		t.Fatalf("POST as text: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("plain-text POST answered %d, want 415", res.StatusCode)
	}

	if called {
		t.Fatal("the update hook ran for a request it should have refused")
	}
}

func TestUpdateHookFailureIsReported(t *testing.T) {
	srv := serveHooks(t, Hooks{Update: func(string) error {
		return errors.New("the download wasn't a Windows program")
	}})

	res, err := http.Post(srv.URL+"/api/update", "application/json", strings.NewReader(`{"url":"https://github.com/voidxr0/mimic/raw/v1.1.0/dist/mimic.exe"}`))
	if err != nil {
		t.Fatalf("POST /api/update: %v", err)
	}
	defer res.Body.Close()

	while, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("got %d, want 502", res.StatusCode)
	}
	if !strings.Contains(string(while), "Windows program") {
		t.Fatalf("got %s, want the reason", while)
	}
}

func TestUpdateWithoutHook(t *testing.T) {
	srv := serveHooks(t, Hooks{})

	res, err := http.Post(srv.URL+"/api/update", "application/json", strings.NewReader(`{"url":"https://example.com/x.exe"}`))
	if err != nil {
		t.Fatalf("POST /api/update: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("got %d, want 503 when this build can't update itself", res.StatusCode)
	}
}
