// Package config loads the node's runtime configuration from environment
// variables. Every node (party, optionally coordinator) is configured
// identically in shape; only the values differ per node (see deploy/).
package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/mahdiidarabi/tss-wallet/internal/peers"
)

// Config holds everything a node needs to boot: which party it is, who its
// peers are, whether it also runs the coordinator role, and its secrets.
type Config struct {
	SelfIndex int
	Peers     []peers.Peer

	InternalToken string
	PartyEncKey   string

	DBDSN string

	CoordinatorEnabled bool
	AdminUser          string
	AdminPass          string

	ListenParty string
	ListenCoord string
}

// Load reads and validates the environment. It fails closed: any missing
// required variable is an error rather than a silently-wrong default.
func Load() (*Config, error) {
	selfIndex, err := requireInt("SELF_INDEX")
	if err != nil {
		return nil, err
	}

	peersRaw, err := requireEnv("PEERS")
	if err != nil {
		return nil, err
	}
	parsedPeers, err := peers.ParsePeers(peersRaw)
	if err != nil {
		return nil, fmt.Errorf("parsing PEERS: %w", err)
	}
	if _, ok := peers.Find(parsedPeers, selfIndex); !ok {
		return nil, fmt.Errorf("SELF_INDEX %d not present in PEERS", selfIndex)
	}

	internalToken, err := requireEnv("INTERNAL_TOKEN")
	if err != nil {
		return nil, err
	}

	partyEncKey, err := requireEnv("PARTY_ENC_KEY")
	if err != nil {
		return nil, err
	}

	dbDSN, err := requireEnv("DB_DSN")
	if err != nil {
		return nil, err
	}

	coordinatorEnabled, _ := strconv.ParseBool(getEnv("COORDINATOR_ENABLED", "false"))

	cfg := &Config{
		SelfIndex:          selfIndex,
		Peers:              parsedPeers,
		InternalToken:      internalToken,
		PartyEncKey:        partyEncKey,
		DBDSN:              dbDSN,
		CoordinatorEnabled: coordinatorEnabled,
		AdminUser:          getEnv("ADMIN_USER", "admin"),
		AdminPass:          getEnv("ADMIN_PASS", ""),
		ListenParty:        getEnv("LISTEN_PARTY", ":9000"),
		ListenCoord:        getEnv("LISTEN_COORD", ":8080"),
	}

	if cfg.CoordinatorEnabled && cfg.AdminPass == "" {
		return nil, fmt.Errorf("ADMIN_PASS is required when COORDINATOR_ENABLED=true")
	}

	return cfg, nil
}

func getEnv(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

func requireEnv(key string) (string, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return "", fmt.Errorf("missing required env var %s", key)
	}
	return v, nil
}

func requireInt(key string) (int, error) {
	v, err := requireEnv(key)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("env var %s must be an integer: %w", key, err)
	}
	return n, nil
}
