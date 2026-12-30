package probe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/saivishnu725/vigil/internal/api"
)

// Client talks to vigil-server's probe API.
type Client struct {
	baseURL string // e.g. "https://vigil.example.com"
	key     string // the region key; empty before enrolling
	http    *http.Client
}

// NewClient returns a Client for the server at baseURL using the region key.
func NewClient(baseURL, key string, httpClient *http.Client) *Client {
	return &Client{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		key:     key,
		http:    httpClient,
	}
}

// Enroll swaps a join code for a region key.
func (c *Client) Enroll(ctx context.Context, joinCode string) (api.EnrollResponse, error) {
	var resp api.EnrollResponse
	err := c.do(ctx, http.MethodPost, api.PathEnroll, api.EnrollRequest{JoinCode: joinCode}, &resp)
	return resp, err
}

// Heartbeat tells the server the probe is alive and returns the region's
// name and status.
func (c *Client) Heartbeat(ctx context.Context, selfHealthy bool) (api.HeartbeatResponse, error) {
	var resp api.HeartbeatResponse
	err := c.do(ctx, http.MethodPost, api.PathHeartbeat, api.HeartbeatRequest{SelfHealthy: selfHealthy}, &resp)
	return resp, err
}

// Monitors returns the scheduled monitors and any manual check for this region.
func (c *Client) Monitors(ctx context.Context) (api.MonitorsResponse, error) {
	var resp api.MonitorsResponse
	err := c.do(ctx, http.MethodGet, api.PathMonitors, nil, &resp)
	return resp, err
}

// SendResults uploads a batch of results.
func (c *Client) SendResults(ctx context.Context, req api.ResultsRequest) error {
	return c.do(ctx, http.MethodPost, api.PathResults, req, nil)
}

func (c *Client) SendLocalResult(ctx context.Context, result api.LocalResult) error {
	return c.do(ctx, http.MethodPost, api.PathLocalResult, result, nil)
}

// do sends body as JSON (if not nil) and decodes the response into out
// (if not nil). Responses other than 2xx become errors.
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var apiErr api.Error
		json.NewDecoder(resp.Body).Decode(&apiErr)
		return fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, apiErr.Error)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
