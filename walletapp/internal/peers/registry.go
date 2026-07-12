// Package peers parses and serves the shared peer registry: the list of all
// TSS parties and their base URLs. The same registry drives both
// coordinator -> party orders and party <-> party TSS message routing.
package peers

import (
	"fmt"
	"strconv"
	"strings"
)

// Peer is one party in the registry: its index and where to reach it. The
// json tags match the wire format used in POST /wallets requests
// (IMPLEMENTATION_PLAN.md §9.1: peers:[{index,base_url}]).
type Peer struct {
	Index   int    `json:"index"`
	BaseURL string `json:"base_url"`
}

// ParsePeers parses the PEERS env var, e.g.
// "0@http://node0:9000,1@http://node1:9000,2@http://node2:9000".
func ParsePeers(raw string) ([]Peer, error) {
	entries := strings.Split(raw, ",")
	result := make([]Peer, 0, len(entries))
	seen := make(map[int]bool, len(entries))

	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.SplitN(entry, "@", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid peer entry %q: want index@base_url", entry)
		}
		index, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil {
			return nil, fmt.Errorf("invalid peer index in %q: %w", entry, err)
		}
		baseURL := strings.TrimRight(strings.TrimSpace(parts[1]), "/")
		if baseURL == "" {
			return nil, fmt.Errorf("empty base_url in %q", entry)
		}
		if seen[index] {
			return nil, fmt.Errorf("duplicate peer index %d", index)
		}
		seen[index] = true
		result = append(result, Peer{Index: index, BaseURL: baseURL})
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("PEERS must contain at least one entry")
	}
	return result, nil
}

// Find returns the peer with the given index, if present.
func Find(all []Peer, index int) (Peer, bool) {
	for _, p := range all {
		if p.Index == index {
			return p, true
		}
	}
	return Peer{}, false
}

// Others returns every peer except the one at selfIndex.
func Others(all []Peer, selfIndex int) []Peer {
	result := make([]Peer, 0, len(all))
	for _, p := range all {
		if p.Index != selfIndex {
			result = append(result, p)
		}
	}
	return result
}
