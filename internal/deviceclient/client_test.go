// internal/deviceclient/client_test.go
package deviceclient_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abdihaikal/snackbox/internal/deviceclient"
)

func TestRejectInvalidResponse(t *testing.T) {
	for _, tc := range []struct{ name, body string }{{"trailing", `{} {}`}, {"unknown", `{"unexpected":1}`}, {"oversized", strings.Repeat(" ", 257<<10)}} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, tc.body) }))
			defer srv.Close()
			if _, err := deviceclient.New(srv.URL, map[string]string{"SB-0001": "token"}).Config(context.Background(), "SB-0001"); err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}
