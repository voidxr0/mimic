// Package uiweb serves the embedded liquid-glass interface and the small JSON
// API the recorder talks to over loopback.
//
// It is pure Go with no Windows imports, so the server can be exercised on any
// machine, while the exe keeps the single-file, no-cgo promise.
package uiweb

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"

	"mimic/internal/macrolib"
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
	Macro      string  `json:"macro"`
	Steps      int     `json:"steps"`
	DurationMs int64   `json:"durationMs"`
	File       string  `json:"file"`
	Version    string  `json:"version,omitempty"`
	Events     []Event `json:"events"`
}

// Action is one request from the panel.
type Action struct {
	Do    string `json:"do"`
	Name  string `json:"name"`
	To    string `json:"to"`
	Value int    `json:"value"`
}

// Hooks connect the HTTP side to the recorder. Action returns a message to show
// the caller when the request must be refused, or "" when it was accepted.
//
// Store is the origin of the licence Worker. The embedded page asks this server
// for /api/store and /api/redeem, and the server forwards those two paths there:
// the page stays on one origin, so the Worker needs no CORS, and paying inside
// the app unlocks the app. Empty means "no store configured".
type Hooks struct {
	State  func() State
	List   func() ([]macrolib.Meta, error)
	Action func(Action) string
	Store  string

	// Version compares this build with the newest release, for the update
	// button. Update fetches that release and swaps it in; it ends the process
	// shortly after returning, so the answer is written first.
	Version func() (any, error)
	Update  func(url string) error
}

// storeClient bounds how long a licence check may take before the panel gives up.
var storeClient = &http.Client{Timeout: 12 * time.Second}

func handler(assets fs.FS, hooks Hooks) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		writeState(w, hooks)
	})

	mux.HandleFunc("/api/macros", func(w http.ResponseWriter, r *http.Request) {
		macros := []macrolib.Meta{}
		if hooks.List != nil {
			list, err := hooks.List()
			if err != nil {
				http.Error(w, "could not read the macro folder", http.StatusInternalServerError)
				return
			}
			if list != nil {
				macros = list
			}
		}
		writeJSON(w, http.StatusOK, struct {
			Macros []macrolib.Meta `json:"macros"`
		}{macros})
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
		var action Action
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&action); err != nil {
			http.Error(w, "bad JSON", http.StatusBadRequest)
			return
		}
		if hooks.Action != nil {
			if msg := hooks.Action(action); msg != "" {
				http.Error(w, msg, http.StatusConflict)
				return
			}
		}
		writeState(w, hooks)
	})

	for _, path := range []string{"/api/store", "/api/redeem", "/api/claim", "/api/revoke"} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			forwardStore(w, r, hooks)
		})
	}

	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		if hooks.Version == nil {
			writeJSON(w, http.StatusServiceUnavailable, struct {
				Error string `json:"error"`
			}{"Updates are checked by the app itself."})
			return
		}
		info, err := hooks.Version()
		if err != nil {
			writeJSON(w, http.StatusBadGateway, struct {
				Error string `json:"error"`
			}{err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, info)
	})

	mux.HandleFunc("/api/update", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "use POST", http.StatusMethodNotAllowed)
			return
		}
		if hooks.Update == nil {
			writeJSON(w, http.StatusServiceUnavailable, struct {
				Error string `json:"error"`
			}{"This build can't update itself."})
			return
		}
		if !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "expected JSON", http.StatusUnsupportedMediaType)
			return
		}
		var req struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req); err != nil {
			http.Error(w, "bad JSON", http.StatusBadRequest)
			return
		}
		if err := hooks.Update(req.URL); err != nil {
			writeJSON(w, http.StatusBadGateway, struct {
				Error string `json:"error"`
			}{err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Restarting bool `json:"restarting"`
		}{true})
	})

	mux.Handle("/", http.FileServer(http.FS(assets)))
	return mux
}

// forwardStore passes a licence request to the licence Worker and copies its
// answer back verbatim, so the panel's own fetch calls stay same-origin.
func forwardStore(w http.ResponseWriter, r *http.Request, hooks Hooks) {
	if hooks.Store == "" {
		writeJSON(w, http.StatusServiceUnavailable, struct {
			Error string `json:"error"`
		}{"This build has no store configured, so it can't check a key."})
		return
	}

	var body io.Reader
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, struct {
				Error string `json:"error"`
			}{"That request was too large."})
			return
		}
		body = bytes.NewReader(data)
	}

	target := strings.TrimRight(hooks.Store, "/") + r.URL.Path
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, body)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, struct {
			Error string `json:"error"`
		}{"Couldn't reach the store."})
		return
	}
	if contentType := r.Header.Get("Content-Type"); contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	res, err := storeClient.Do(req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, struct {
			Error string `json:"error"`
		}{"Couldn't reach the store — check your connection."})
		return
	}
	defer res.Body.Close()

	answer, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, struct {
			Error string `json:"error"`
		}{"The store's answer was cut off."})
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(answer)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeState(w http.ResponseWriter, hooks Hooks) {
	state := State{}
	if hooks.State != nil {
		state = hooks.State()
	}
	writeJSON(w, http.StatusOK, struct {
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
