// internal/httpapi/private.go
package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"mime"
	"net/http"

	"github.com/abdihaikal/snackbox/internal/domain"
	"github.com/abdihaikal/snackbox/internal/protocol"
)

const (
	maxRequestBytes     = 128 << 10
	maxAdmittedRequests = 32
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "about:blank", "title": http.StatusText(status), "status": status, "detail": detail})
}

func Private(c SalesService, tokens map[string]string) http.Handler {
	tokens = maps.Clone(tokens)
	mux := http.NewServeMux()

	authenticate := func(w http.ResponseWriter, r *http.Request) (string, bool) {
		id := r.PathValue("machine")
		token, ok := tokens[id]
		if !ok || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="snackbox"`)
			problem(w, http.StatusUnauthorized, "invalid machine identity")
			return "", false
		}
		return id, true
	}

	mux.HandleFunc("GET /v1/machines/{machine}/config", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := authenticate(w, r); !ok {
			return
		}

		cfg, ready := c.CurrentConfig()
		if !ready {
			problem(w, http.StatusServiceUnavailable, "storage unavailable")
			return
		}

		writeJSON(w, http.StatusOK, cfg)
	})

	mux.HandleFunc("POST /v1/machines/{machine}/sales", func(w http.ResponseWriter, r *http.Request) {
		id, ok := authenticate(w, r)
		if !ok {
			return
		}

		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			problem(w, http.StatusUnsupportedMediaType, "expected JSON")
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
		defer r.Body.Close()

		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		var b domain.Batch
		if err := dec.Decode(&b); err != nil {
			var size *http.MaxBytesError
			if errors.As(err, &size) {
				problem(w, http.StatusRequestEntityTooLarge, "body too large")
			} else {
				problem(w, http.StatusBadRequest, "invalid batch")
			}
			return
		}

		if err := dec.Decode(new(any)); err != io.EOF {
			var size *http.MaxBytesError
			if errors.As(err, &size) {
				problem(w, http.StatusRequestEntityTooLarge, "body too large")
			} else {
				problem(w, http.StatusBadRequest, "trailing JSON")
			}
			return
		}

		if len(b.Events) == 0 || len(b.Events) > protocol.MaxBatch {
			problem(w, http.StatusBadRequest, "invalid batch size")
			return
		}

		out := domain.Receipt{Results: make([]domain.Result, 0, len(b.Events))}
		for _, e := range b.Events {
			if r.Context().Err() != nil {
				return
			}
			res, err := c.Apply(id, e)
			if err != nil {
				problem(w, http.StatusServiceUnavailable, "storage unavailable; retry unconfirmed events")
				return
			}
			out.Results = append(out.Results, res)
		}

		writeJSON(w, http.StatusOK, out)
	})

	slots := make(chan struct{}, maxAdmittedRequests)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")

		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.Header().Set("Retry-After", "1")
			problem(w, http.StatusServiceUnavailable, "private API busy")
			return
		}

		mux.ServeHTTP(w, r)
	})
}
