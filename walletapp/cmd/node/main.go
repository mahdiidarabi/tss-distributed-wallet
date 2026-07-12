// Command node is the single binary that runs on every wallet node. Every
// node runs two HTTP servers: the party server (:9000, node-to-node API)
// and the admin server (:8080, human web UI). The admin server's
// orchestration features are enabled only when COORDINATOR_ENABLED=true.
// See IMPLEMENTATION_PLAN.md §4-5, §10.
package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/mahdiidarabi/tss-wallet/internal/admin"
	"github.com/mahdiidarabi/tss-wallet/internal/config"
	"github.com/mahdiidarabi/tss-wallet/internal/db"
	"github.com/mahdiidarabi/tss-wallet/internal/partysvc"
	"github.com/mahdiidarabi/tss-wallet/internal/peers"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	gormDB, err := db.Open(cfg.DBDSN)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	if err := db.AutoMigrate(gormDB); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	if err := db.SeedPeers(gormDB, cfg.Peers); err != nil {
		log.Fatalf("seed peers: %v", err)
	}

	// ctx becomes "done" the moment this process receives Ctrl+C (SIGINT)
	// or a shutdown request (SIGTERM, what `docker stop` sends). Nothing
	// happens immediately when that signal arrives — code has to actively
	// check ctx (like the `<-ctx.Done()` line further down, which blocks
	// until exactly that moment) or pass ctx into something that checks it
	// for them (like an HTTP request). `defer stop()` just means "release
	// the signal handler when main() returns," which is good cleanup
	// hygiene even though this process is about to exit anyway.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	checkPeersAtBoot(ctx, cfg)

	// The party service is shared: the party HTTP server (:9000) wraps it,
	// and the admin server (:8080) calls it in-process for this node's local
	// actions. Both see the exact same DB and secrets.
	party := partysvc.New(cfg, gormDB)

	// This node always runs the party-role HTTP server. `go serve(...)`
	// starts serve() running concurrently ("in its own goroutine") instead
	// of waiting for it to finish before continuing — and it never finishes
	// on its own, it just serves HTTP requests forever, so this is the only
	// way main() can go on to also start the admin server and then wait for
	// a shutdown signal.
	partyServer := &http.Server{Addr: cfg.ListenParty, Handler: partysvc.NewRouter(party)}
	log.Printf("party role listening on %s (self_index=%d)", cfg.ListenParty, cfg.SelfIndex)
	go serve(partyServer)

	// The admin web server runs on EVERY node too (a second, independent
	// goroutine on its own port). Its orchestration features are gated by
	// COORDINATOR_ENABLED inside admin.NewRouter, but the server itself —
	// with this node's local register-words / generate-children pages —
	// always runs.
	adminServer := &http.Server{Addr: cfg.ListenCoord, Handler: admin.NewRouter(cfg, party)}
	role := "party-only"
	if cfg.CoordinatorEnabled {
		role = "coordinator + party"
	}
	log.Printf("admin panel listening on %s (%s)", cfg.ListenCoord, role)
	go serve(adminServer)

	servers := []*http.Server{partyServer, adminServer}

	// Block here — do nothing — until ctx.Done() fires, i.e. until a
	// shutdown signal arrives. `<-someChannel` (with no `x :=` in front)
	// means "wait for a value to arrive on this channel, then discard it";
	// ctx.Done() returns exactly that kind of channel.
	<-ctx.Done()
	log.Println("shutting down")

	// Give in-flight HTTP requests up to 10 seconds to finish before the
	// process exits, instead of cutting every connection instantly.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, s := range servers {
		if err := s.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown error: %v", err)
		}
	}
}

// serve runs one HTTP server until it's told to stop (via Shutdown, called
// from main above) or it fails to start in the first place. It's meant to
// be called as `go serve(s)` — run in the background — never called
// directly, which is why it doesn't return anything useful: nothing is
// there to receive a return value from a goroutine that was never waited
// on.
func serve(s *http.Server) {
	if err := s.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server %s: %v", s.Addr, err)
	}
}

// checkPeersAtBoot best-effort pings every configured peer so boot-time
// misconfiguration (unreachable peer, wrong token) is visible in logs
// immediately rather than on the first real keygen/sign.
func checkPeersAtBoot(ctx context.Context, cfg *config.Config) {
	client := peers.NewClient(cfg.InternalToken)
	for _, p := range peers.Others(cfg.Peers, cfg.SelfIndex) {
		ok, err := client.CheckHealth(ctx, p)
		if err != nil {
			log.Printf("peer %d (%s) health check failed: %v", p.Index, p.BaseURL, err)
		} else if !ok {
			log.Printf("peer %d (%s) unhealthy", p.Index, p.BaseURL)
		} else {
			log.Printf("peer %d (%s) healthy", p.Index, p.BaseURL)
		}
	}
}
