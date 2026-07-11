// Command node is the single binary that runs on every wallet node. It
// always serves the party role; if COORDINATOR_ENABLED=true it also serves
// the coordinator role. See IMPLEMENTATION_PLAN.md §4-5.
package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/mahdiidarabi/tss-wallet/internal/config"
	"github.com/mahdiidarabi/tss-wallet/internal/coordinator"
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

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	checkPeersAtBoot(ctx, cfg)

	svc := partysvc.New(cfg, gormDB)
	partyServer := &http.Server{Addr: cfg.ListenParty, Handler: partysvc.NewRouter(svc)}

	servers := []*http.Server{partyServer}
	log.Printf("party role listening on %s (self_index=%d)", cfg.ListenParty, cfg.SelfIndex)
	go serve(partyServer)

	if cfg.CoordinatorEnabled {
		coordServer := &http.Server{Addr: cfg.ListenCoord, Handler: coordinator.NewRouter(cfg)}
		servers = append(servers, coordServer)
		log.Printf("coordinator role listening on %s", cfg.ListenCoord)
		go serve(coordServer)
	}

	<-ctx.Done()
	log.Println("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, s := range servers {
		if err := s.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown error: %v", err)
		}
	}
}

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
		switch {
		case err != nil:
			log.Printf("peer %d (%s) health check failed: %v", p.Index, p.BaseURL, err)
		case !ok:
			log.Printf("peer %d (%s) unhealthy", p.Index, p.BaseURL)
		default:
			log.Printf("peer %d (%s) healthy", p.Index, p.BaseURL)
		}
	}
}
