package peers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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
		httpClient: &http.Client{Timeout: 30 * time.Second},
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
	// defer means "run this line right before the function returns, no
	// matter which return statement is hit." We use it here so the
	// connection always gets closed and released back to Go's HTTP
	// connection pool, even though there are two return statements below
	// (and even if a future edit adds more).
	defer resp.Body.Close()

	return resp.StatusCode == http.StatusOK, nil
}

// PostJSON POSTs reqBody as JSON to path on the given peer, and decodes a
// JSON response into respBody (if non-nil). A non-2xx response is returned
// as an error including the peer's response body for debuggability.
//
// reqBody and respBody are typed "any" (meaning: any Go value at all) so
// this one function can be reused for every different request/response
// shape in orchestrator.go (peerCreateWalletRequest, peerChildInfo, etc.)
// instead of writing a near-identical HTTP-call function for each one.
// respBody must be a pointer (e.g. &myStruct) so json.Unmarshal can write
// the decoded result into it — passing a non-pointer would silently
// decode into a throwaway copy and the caller would never see the result.
func (c *Client) PostJSON(ctx context.Context, peer Peer, path string, reqBody, respBody any) error {
	encoded, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("encoding request for peer %d: %w", peer.Index, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, peer.BaseURL+path, bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("building request for peer %d: %w", peer.Index, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("calling peer %d %s: %w", peer.Index, path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading response from peer %d %s: %w", peer.Index, path, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("peer %d %s returned %d: %s", peer.Index, path, resp.StatusCode, string(body))
	}

	if respBody != nil && len(body) > 0 {
		if err := json.Unmarshal(body, respBody); err != nil {
			return fmt.Errorf("decoding response from peer %d %s: %w", peer.Index, path, err)
		}
	}
	return nil
}
