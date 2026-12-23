package studio

import (
	_ "embed"
	"encoding/json"
	"net"
	"net/http"

	"github.com/altrace-dev-role/rashomon/enterprise/compiler"
	"github.com/altrace-dev-role/rashomon/internal/ui/pagetext"
)

//go:embed assets/studio.html
var page string

type view struct {
	// Live is set when a server is behind the page, so Approve writes files.
	Live     bool      `json:"live"`
	Episodes []Episode `json:"episodes"`
}

// Page is the screen over episodes, as one file that loads nothing.
func Page(episodes []Episode, live bool) ([]byte, error) {
	return pagetext.Fill(page, view{Live: live, Episodes: episodes})
}

// local refuses a request that did not come for this machine by name: a web
// page elsewhere can point a name of its own at 127.0.0.1.
func local(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			http.Error(w, "this server answers to localhost only", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin refuses a write another site's page sent. A JSON content type
// cannot be sent across origins without a preflight this server never grants.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return r.Header.Get("Content-Type") == "application/json" && (o == "" || o == "http://"+r.Host)
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// Handler serves the page and its API. Approved files are written under out.
func Handler(episodes []Episode, out string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		b, err := Page(episodes, true)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("GET /api/episodes", func(w http.ResponseWriter, _ *http.Request) { reply(w, episodes) })
	mux.HandleFunc("POST /api/episodes/{id}/approve", func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			http.Error(w, "approve from the studio's own page", http.StatusForbidden)
			return
		}
		for _, e := range episodes {
			if e.ID != r.PathValue("id") {
				continue
			}
			if !e.Replay.Safe() {
				http.Error(w, "the guard blocks a change the repository's check accepted", http.StatusConflict)
				return
			}
			files, err := compiler.Approve(out, e.Rule.Rule, e.Provenance)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			reply(w, map[string]any{"dir": out, "files": files})
			return
		}
		http.NotFound(w, r)
	})
	return local(mux)
}
