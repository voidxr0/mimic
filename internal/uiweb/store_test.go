package uiweb

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// hit is one request the double Worker received.
type hit struct {
	method      string
	path        string
	contentType string
	body        string
}

// storeDouble stands in for the deployed licence Worker.
func storeDouble(t *testing.T, status int, answer string) (*httptest.Server, *[]hit) {
	t.Helper()
	hits := []hit{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		hits = append(hits, hit{r.Method, r.URL.Path, r.Header.Get("Content-Type"), string(body)})
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func serve(t *testing.T, store string) *httptest.Server {
	t.Helper()
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<html></html>")}}
	srv := httptest.NewServer(handler(assets, Hooks{Store: store}))
	t.Cleanup(srv.Close)
	return srv
}

func post(t *testing.T, base, path, body string) (int, string) {
	t.Helper()
	res, err := http.Post(base+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(data)
}

func TestRedeemGoesThroughTheStore(t *testing.T) {
	store, hits := storeDouble(t, 200, `{"plan":"lifetime"}`)
	srv := serve(t, store.URL)

	status, body := post(t, srv.URL, "/api/redeem", `{"key":"KEY-1"}`)
	if status != 200 || !strings.Contains(body, `"lifetime"`) {
		t.Fatalf("redeem: got %d %s, want the store's 200 and plan", status, body)
	}
	if len(*hits) != 1 {
		t.Fatalf("store saw %d requests, want 1", len(*hits))
	}
	got := (*hits)[0]
	if got.method != http.MethodPost || got.path != "/api/redeem" {
		t.Fatalf("store saw %s %s, want POST /api/redeem", got.method, got.path)
	}
	if got.body != `{"key":"KEY-1"}` || !strings.Contains(got.contentType, "application/json") {
		t.Fatalf("store saw %q (%s), want the key as JSON", got.body, got.contentType)
	}
}

func TestRefusalsKeepTheirStatus(t *testing.T) {
	cases := []struct {
		status int
		answer string
	}{
		{403, `{"error":"That license was refunded."}`},
		{404, `{"error":"That key isn't valid for Mimic."}`},
		{503, `{"error":"This store is not set up yet."}`},
	}
	for _, c := range cases {
		store, _ := storeDouble(t, c.status, c.answer)
		srv := serve(t, store.URL)

		status, body := post(t, srv.URL, "/api/redeem", `{"key":"K"}`)
		if status != c.status {
			t.Fatalf("%d: got status %d, want %d", c.status, status, c.status)
		}
		var parsed map[string]string
		if err := json.Unmarshal([]byte(body), &parsed); err != nil {
			t.Fatalf("%d: answer is not the store's JSON: %q", c.status, body)
		}
		if parsed["error"] == "" {
			t.Fatalf("%d: the store's reason was dropped", c.status)
		}
	}
}

func TestStoreLinksComeThrough(t *testing.T) {
	store, hits := storeDouble(t, 200, `{"quarterly":"https://gum.test/q","lifetime":"https://gum.test/l","configured":true}`)
	srv := serve(t, store.URL)

	res, err := http.Get(srv.URL + "/api/store")
	if err != nil {
		t.Fatalf("GET /api/store: %v", err)
	}
	defer res.Body.Close()
	var body struct {
		Quarterly  string `json:"quarterly"`
		Lifetime   string `json:"lifetime"`
		Configured bool   `json:"configured"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("store answer: %v", err)
	}
	if body.Lifetime != "https://gum.test/l" || !body.Configured {
		t.Fatalf("got %+v, want the deployment's links and configured=true", body)
	}
	if (*hits)[0].method != http.MethodGet {
		t.Fatalf("store saw %s, want a GET", (*hits)[0].method)
	}
}

func TestNoStoreConfigured(t *testing.T) {
	srv := serve(t, "")

	status, body := post(t, srv.URL, "/api/redeem", `{"key":"K"}`)
	if status != http.StatusServiceUnavailable {
		t.Fatalf("got status %d, want 503 when no store is configured", status)
	}
	if !strings.Contains(body, "error") {
		t.Fatalf("got %q, want a JSON error the panel can show", body)
	}
}

func TestRecorderRoutesStillWork(t *testing.T) {
	// The forwarder must not shadow the routes the recorder itself serves.
	srv := serve(t, "")
	res, err := http.Get(srv.URL + "/api/state")
	if err != nil {
		t.Fatalf("GET /api/state: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("/api/state answered %d", res.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("/api/state is not JSON: %v", err)
	}
	if body["bridge"] != true {
		t.Fatalf("/api/state lost its bridge flag: %+v", body)
	}
}
