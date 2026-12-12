// internal/httpapi/private_test.go
package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/abdihaikal/snackbox/internal/domain"
	"github.com/abdihaikal/snackbox/internal/httpapi"
)

type busyService struct {
	entered chan struct{}
	release chan struct{}
}

func (s busyService) CurrentConfig() (domain.Config, bool) {
	s.entered <- struct{}{}
	<-s.release
	return domain.Config{Version: 1, Product: "TEST", Currency: "USD", Base: 10}, true
}

func (s busyService) Apply(string, domain.Event) (domain.Result, error) { return domain.Result{}, nil }

func TestAdmissionBound(t *testing.T) {
	s := busyService{make(chan struct{}, 32), make(chan struct{})}
	h := httpapi.Private(s, map[string]string{"SB-0001": "test-token"})
	var wg sync.WaitGroup
	defer func() { close(s.release); wg.Wait() }()

	request := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/machines/SB-0001/config", nil)
		r.Header.Set("Authorization", "Bearer test-token")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w := request(); w.Code != 200 {
				t.Errorf("admitted: %d", w.Code)
			}
		}()
	}

	timeout := time.After(5 * time.Second)
	for i := 0; i < 32; i++ {
		select {
		case <-s.entered:
		case <-timeout:
			t.Fatal("handlers did not enter")
		}
	}

	w := request()
	if w.Code != 503 || w.Header().Get("Retry-After") == "" {
		t.Fatalf("overload %d %v", w.Code, w.Header())
	}
}
