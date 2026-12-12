// internal/deviceclient/client.go
package deviceclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"time"

	"github.com/abdihaikal/snackbox/internal/domain"
)

type Client struct {
	base   string
	tokens map[string]string
	http   *http.Client
}

func (c *Client) request(ctx context.Context, id, method, route string, body any, dst any) error {
	var reader io.Reader

	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.base+"/v1/machines/"+url.PathEscape(id)+route, reader)
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Bearer "+c.tokens[id])
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("sync HTTP %d", resp.StatusCode)
	}

	const maxResponse = 256 << 10

	b, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return err
	}

	if len(b) > maxResponse {
		return errors.New("sync response too large")
	}

	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}

	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New("trailing sync JSON")
	}

	return nil
}

func New(base string, tokens map[string]string) *Client {
	return &Client{
		base:   base,
		tokens: maps.Clone(tokens),
		http: &http.Client{
			Timeout:       3 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Client) Config(ctx context.Context, id string) (domain.Config, error) {
	var out domain.Config
	err := c.request(ctx, id, http.MethodGet, "/config", nil, &out)
	return out, err
}

func (c *Client) Upload(ctx context.Context, id string, b domain.Batch) (domain.Receipt, error) {
	var out domain.Receipt
	err := c.request(ctx, id, http.MethodPost, "/sales", b, &out)
	return out, err
}
