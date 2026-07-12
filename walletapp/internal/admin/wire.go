package admin

import "github.com/mahdiidarabi/tss-wallet/internal/peers"

// This file names every JSON shape the coordinator sends to a peer node
// during fan-out. We always give these a name, even though each is used
// once, instead of writing the struct inline where it's used — a named type
// is easy to find with a text search and easy to read on its own.
//
// Notice what's NOT here: there is no "words" field anywhere. Fan-out only
// ever carries a wallet config or an empty mnemonic model. Words are
// registered locally on each party and never cross the network (§7).

// peerCreateWalletRequest is what we POST to a peer's own /wallets
// (IMPLEMENTATION_PLAN.md §9.1). It mirrors partysvc's createWalletRequest —
// that's expected, since it's the same request crossing the network.
type peerCreateWalletRequest struct {
	Name         string       `json:"name"`
	Scheme       string       `json:"scheme"`
	MinSigners   int          `json:"min_signers"`
	TotalParties int          `json:"total_parties"`
	SelfIndex    int          `json:"self_index"`
	Peers        []peers.Peer `json:"peers"`
}

// peerCreateMnemonicModelRequest is what we POST to a peer's own
// /wallets/:wallet/mnemonics to create the empty model. Name + scheme only.
type peerCreateMnemonicModelRequest struct {
	Name   string `json:"name"`
	Scheme string `json:"scheme"`
}
