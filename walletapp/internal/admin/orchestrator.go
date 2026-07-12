// Orchestration (fan-out) — only used on coordinator-enabled nodes.
//
// The coordinator addresses every peer over HTTP through the peer registry,
// INCLUDING itself (at its own listed base_url) — it never special-cases
// "self" as a direct in-process call. That uniformity is what lets any node
// coordinate (IMPLEMENTATION_PLAN.md §4, §9.2).
//
// Crucially, fan-out only ever carries NON-secret data: a wallet config, or
// an empty mnemonic model ({name, scheme}). Words are never fanned out —
// each party registers its own words locally (see partysvc.RegisterWords).
package admin

import (
	"context"
	"fmt"
)

// See wire.go for the named request types this file sends to peers
// (peerCreateWalletRequest, peerCreateMnemonicModelRequest).

// --- Wallet creation ---

// CreateWalletRequest is the operator-facing request
// (IMPLEMENTATION_PLAN.md §9.2 POST /api/wallets); the coordinator expands
// it per-peer before fanning out.
type CreateWalletRequest struct {
	Name         string
	Scheme       string
	MinSigners   int
	TotalParties int
}

// PeerOutcome is one peer's result from a fan-out: which party, and whether
// it succeeded. Used for both wallet and mnemonic-model fan-outs, since both
// just need "did this peer accept it?".
type PeerOutcome struct {
	PartyIndex int
	Err        error
}

// CreateWallet fans POST /wallets out to every peer in the registry, each
// with its own self_index, and reports a per-peer outcome so the caller can
// see exactly which nodes succeeded.
func (s *Service) CreateWallet(ctx context.Context, req CreateWalletRequest) []PeerOutcome {
	outcomes := make([]PeerOutcome, 0, len(s.Cfg.Peers))
	for _, p := range s.Cfg.Peers {
		body := peerCreateWalletRequest{
			Name:         req.Name,
			Scheme:       req.Scheme,
			MinSigners:   req.MinSigners,
			TotalParties: req.TotalParties,
			SelfIndex:    p.Index, // each peer gets its own index, not ours
			Peers:        s.Cfg.Peers,
		}
		err := s.Client.PostJSON(ctx, p, "/wallets", body, nil)
		outcomes = append(outcomes, PeerOutcome{PartyIndex: p.Index, Err: err})
	}
	return outcomes
}

// --- Mnemonic model creation ---

// CreateMnemonicModel fans out an EMPTY mnemonic model {name, scheme} to
// every peer's POST /wallets/:wallet/mnemonics. NO words are involved — this
// only creates the slot each party will later register its own words into.
// The scheme is taken from the wallet (looked up locally), so the caller
// only has to supply the model name.
func (s *Service) CreateMnemonicModel(ctx context.Context, walletName, name string) ([]PeerOutcome, error) {
	wallet, err := s.Party.FindWallet(walletName)
	if err != nil {
		return nil, fmt.Errorf("looking up wallet: %w", err)
	}
	if wallet == nil {
		return nil, fmt.Errorf("wallet not found: %s", walletName)
	}

	path := fmt.Sprintf("/wallets/%s/mnemonics", walletName)
	outcomes := make([]PeerOutcome, 0, len(s.Cfg.Peers))
	for _, p := range s.Cfg.Peers {
		body := peerCreateMnemonicModelRequest{Name: name, Scheme: wallet.Scheme}
		err := s.Client.PostJSON(ctx, p, path, body, nil)
		outcomes = append(outcomes, PeerOutcome{PartyIndex: p.Index, Err: err})
	}
	return outcomes, nil
}
