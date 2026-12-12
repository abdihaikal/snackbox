// internal/httpapi/public.go
package httpapi

import (
	"bytes"
	_ "embed"
	"html/template"
	"log/slog"
	"net/http"

	"github.com/abdihaikal/snackbox/internal/simulator"
)

//go:embed dashboard.html
var dashboard string

var page = template.Must(
	template.New("dashboard").Parse(dashboard),
)

type Readiness interface {
	Ready() bool
}

type ViewSource interface {
	View() simulator.View
}

func Public(c Readiness, s ViewSource) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")

		var buf bytes.Buffer
		if err := page.Execute(&buf, s.View()); err != nil {
			slog.Error("dashboard template", "error", err)
			problem(w, http.StatusInternalServerError, "dashboard unavailable")
			return
		}

		_, _ = w.Write(buf.Bytes())
	})

	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, s.View()) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if !c.Ready() || s.View().State == "halted" {
			problem(w, http.StatusServiceUnavailable, "demo halted")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
		mux.ServeHTTP(w, r)
	})
}
