// Package uiweb serves the embedded liquid-glass interface and the small JSON
// API the recorder talks to over loopback.
//
// It is pure Go with no Windows imports, so the server can be exercised on any
// machine, while the exe keeps the single-file, no-cgo promise.
package uiweb

import (
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"
)

// Event is one captured input event, already described for display.
type Event struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	AtMs int64  `json:"at"`
}

// State is what the interface polls for.
type State struct {
	Recording  bool    `json:"recording"`
	Playing    bool    `json:"playing"`
	Repeats    int     `json:"repeats"`
	Steps      int     `json:"steps"`
	DurationMs int64   `json:"durationMs"`
	File       string  `json:"file"`
	Events     []Event `json:"events"`
}

// Hooks connect the HTTP side to the recorder. Action returns a message to show
// the caller when the request must be refused, or "" when it was accepted.
type Hooks struct {
	State  func() State
	Action func(name string, value int) string
}

type actionRequest struct {
	Do    string `json:"do"`
	Value int    `json:"value"`
}

func handler(assets fs.FS, hooks Hooks) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		writeState(w, hooks)
	})

	mux.HandleFunc("/api/action", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "use POST", http.StatusMethodNotAllowed)
			return
		}
		// Requiring JSON means a browser has to preflight any cross-origin
		// request, and this server answers no preflight — so a random web page
		// cannot drive the recorder through the local port.
		if !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "expected JSON", http.StatusUnsupportedMediaType)
			return
		}
		var req actionRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			http.Error(w, "bad JSON", http.StatusBadRequest)
			return
		}
		if hooks.Action != nil {
			if msg := hooks.Action(req.Do, req.Value); msg != "" {
				http.Error(w, msg, http.StatusConflict)
				return
			}
		}
		writeState(w, hooks)
	})

	mux.Handle("/", http.FileServer(http.FS(assets)))
	return mux
}

func writeState(w http.ResponseWriter, hooks Hooks) {
	state := State{}
	if hooks.State != nil {
		state = hooks.State()
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(struct {
		State
		Bridge bool `json:"bridge"`
	}{state, true})
}

// Start serves the interface on a loopback port and returns the URL to open.
func Start(assets fs.FS, hooks Hooks) (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	srv := &http.Server{
		Handler:           handler(assets, hooks),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = srv.Serve(ln) }()
	return "http://" + ln.Addr().String() + "/", nil
}
