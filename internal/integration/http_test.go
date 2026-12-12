// internal/integration/http_test.go
package integration_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abdihaikal/snackbox/internal/cloud"
	"github.com/abdihaikal/snackbox/internal/domain"
	"github.com/abdihaikal/snackbox/internal/httpapi"
	"github.com/abdihaikal/snackbox/internal/scenario"
	"github.com/abdihaikal/snackbox/internal/snapshot"
)

func TestPrivateAPI(t *testing.T) {
	c := cloudAt(t, 1)
	id := scenario.MachineID(0)
	h := httpapi.Private(c, map[string]string{id: "test-token"})
	e := event(id, 1, 1, c.Snapshot().Config)
	data, _ := json.Marshal(domain.Batch{Events: []domain.Event{e}})
	for _, tc := range []struct {
		name, token, body, content string
		status                     int
	}{{"unauthenticated", "", string(data), "application/json", 401}, {"bad content", "test-token", string(data), "text/plain", 415}, {"trailing", "test-token", string(data) + "{}", "application/json", 400}, {"oversize", "test-token", strings.Repeat(" ", 130<<10), "application/json", 413}, {"valid", "test-token", string(data), "application/json", 200}, {"replay", "test-token", string(data), "application/json", 200}} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/v1/machines/"+id+"/sales", strings.NewReader(tc.body))
			r.Header.Set("Authorization", "Bearer "+tc.token)
			r.Header.Set("Content-Type", tc.content)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
	if c.Snapshot().Machines[id].Sales != 1 {
		t.Fatal("duplicate effect")
	}
	e.Machine = scenario.MachineID(1)
	b, _ := json.Marshal(domain.Batch{Events: []domain.Event{e}})
	r := httptest.NewRequest("POST", "/v1/machines/"+id+"/sales", bytes.NewReader(b))
	r.Header.Set("Authorization", "Bearer test-token")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var out domain.Receipt
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Results) != 1 || out.Results[0].Status != "rejected" {
		t.Fatal(w.Body.String())
	}
}

func TestPartialBatchFailureRetry(t *testing.T) {
	dir := t.TempDir()
	store := &faultStore{File: snapshot.File[domain.CloudState]{Path: filepath.Join(dir, "cloud.json")}}
	c, err := cloud.OpenStore(store, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	if err = advance(c, 1); err != nil {
		t.Fatal(err)
	}
	id := scenario.MachineID(0)
	cfg := c.Snapshot().Config
	payload, _ := json.Marshal(domain.Batch{Events: []domain.Event{event(id, 1, 1, cfg), event(id, 2, 1, cfg)}})
	n := 0
	store.save = func(state domain.CloudState) error {
		n++
		if n == 2 {
			return errors.New("second commit failed")
		}
		return store.File.Save(state)
	}
	send := func(c *cloud.Cloud) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/v1/machines/"+id+"/sales", bytes.NewReader(payload))
		r.Header.Set("Authorization", "Bearer test-token")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		httpapi.Private(c, map[string]string{id: "test-token"}).ServeHTTP(w, r)
		return w
	}
	if w := send(c); w.Code != 503 {
		t.Fatal(w.Code)
	}
	c, err = cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	if c.Snapshot().Machines[id].Sales != 1 {
		t.Fatal("first commit lost")
	}
	w := send(c)
	var out domain.Receipt
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 || len(out.Results) != 2 || out.Results[0].Status != "duplicate" || out.Results[1].Status != "applied" {
		t.Fatal(w.Body.String())
	}
	if m := c.Snapshot().Machines[id]; m.Stock != 98 || m.Sales != 2 {
		t.Fatal(m)
	}
}

func TestProblemDetailsAndAuthChallenge(t *testing.T) {
	c := cloudAt(t, 1)
	w := httptest.NewRecorder()
	httpapi.Private(c, map[string]string{scenario.MachineID(0): "token"}).ServeHTTP(w, httptest.NewRequest("GET", "/v1/machines/SB-0001/config", nil))
	if w.Code != 401 || w.Header().Get("Content-Type") != "application/problem+json" || w.Header().Get("WWW-Authenticate") == "" {
		t.Fatal(w.Code, w.Header())
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["type"] != "about:blank" || body["status"] != float64(401) || body["title"] != "Unauthorized" {
		t.Fatal(body, err)
	}
}
