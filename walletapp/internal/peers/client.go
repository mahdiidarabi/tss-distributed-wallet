package peers

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// Client makes authenticated node-to-node calls against the peer registry.
type Client struct {
	token      string
	httpClient *http.Client
}

// NewClient builds a Client that attaches the shared internal bearer token
// to every request it makes to a peer.
func NewClient(internalToken string) *Client {
	return &Client{
		token:      internalToken,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// CheckHealth calls GET /health on the given peer and reports whether it
// responded with 200 OK.
func (c *Client) CheckHealth(ctx context.Context, peer Peer) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, peer.BaseURL+"/health", nil)
	if err != nil {
		return false, fmt.Errorf("building health request for peer %d: %w", peer.Index, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("calling peer %d health: %w", peer.Index, err)
	}
	defer resp.Body.Close()

	return resp.StatusCode == http.StatusOK, nil
}
