// internal/httpapi/public_test.go
package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abdihaikal/snackbox/internal/httpapi"
	"github.com/abdihaikal/snackbox/internal/simulator"
)

type readyStub struct{}

func (readyStub) Ready() bool { return true }

type viewStub struct{ v simulator.View }

func (s viewStub) View() simulator.View { return s.v }

// Defence in depth: the template must escape data even if upstream validation changes.
func TestDashboardEscapesUntrustedText(t *testing.T) {
	const unsafe = `<script>alert(1)</script>`
	v := simulator.View{State: unsafe, FleetSize: 10}
	w := httptest.NewRecorder()
	httpapi.Public(readyStub{}, viewStub{v}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "SnackBox") {
		t.Fatalf("dashboard failed: %d", w.Code)
	}
	if strings.Contains(w.Body.String(), unsafe) || !strings.Contains(w.Body.String(), "&lt;script&gt;") {
		t.Fatal("dashboard data was not contextually HTML-escaped; use html/template")
	}
}
