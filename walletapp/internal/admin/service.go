// Package admin serves the :8080 web admin panel, which runs on EVERY node
// (see IMPLEMENTATION_PLAN.md §10). Despite the fan-out ("coordinator")
// features it also contains, its main job is per-node administration:
//
//   - Local actions (every node): the operator of THIS node registers THIS
//     node's own mnemonic words and generates THIS node's own child keys.
//     These call partysvc.Service methods in-process; words never leave the
//     node. Always available.
//
//   - Orchestration actions (coordinator-enabled nodes only): create a
//     wallet or an empty mnemonic model and fan it out to every party. No
//     words are ever involved. Available only when COORDINATOR_ENABLED=true.
//
// So a "master" node's panel shows both groups; a party-only node's panel
// shows just the local group.
package admin

import (
	"github.com/mahdiidarabi/tss-wallet/internal/config"
	"github.com/mahdiidarabi/tss-wallet/internal/partysvc"
	"github.com/mahdiidarabi/tss-wallet/internal/peers"
)

// Service backs the admin web UI. It holds the local party service (for
// in-process local actions and reads) and, for orchestration, an
// authenticated HTTP client for fanning out to peers.
type Service struct {
	Cfg    *config.Config
	Party  *partysvc.Service // local actions + local reads, in-process
	Client *peers.Client     // fan-out to peers (orchestration)
}

// New builds an admin Service. It reuses the node's existing party service
// so local admin actions operate on the exact same DB and secrets the
// party role uses — they are literally the same operations, just triggered
// from the web UI instead of an HTTP call.
func New(cfg *config.Config, party *partysvc.Service) *Service {
	return &Service{
		Cfg:    cfg,
		Party:  party,
		Client: peers.NewClient(cfg.InternalToken),
	}
}
