# Implementation Log

Tracks what has actually been built against `documents/IMPLEMENTATION_PLAN.md`,
milestone by milestone (see plan §14). Read this before starting a new
session so you don't re-derive decisions already made. Update it at the end
of every milestone.

---

## Milestone 1 — Scaffold (done)

Plan reference: §14 item 1 ("Scaffold — `walletapp/` module, config incl.
`PEERS` parsing + peer registry + `/health`, GORM/migrations, compose
booting 3 nodes + postgres").

### Decisions made this milestone (not fully pinned down in the plan)

1. **tss-lib fork location.** The plan's repo layout (§5) assumes the
   `tss-lib` fork sits locally as a sibling directory with a relative
   `go.mod replace`. There is no local fork checkout. Instead:
   - Fork lives at `https://github.com/mahdiidarabi/tss-lib`, module path is
     still `github.com/bnb-chain/tss-lib/v2` (unchanged), tagged `v2.1.0`.
     Confirmed `SetDeterministicU` / `DeterministicU` exist at
     `tss/params.go:66-79` and are wired into
     `ecdsa/keygen/round_1.go:43` and `eddsa/keygen/round_1.go:48`.
   - **Not yet added to `walletapp/go.mod`** — nothing imports it yet, and
     adding an unused `require`+`replace` pair would get pruned by tidy
     anyway. Add it in Milestone 2 with:
     ```
     require github.com/bnb-chain/tss-lib/v2 v2.1.0
     replace github.com/bnb-chain/tss-lib/v2 => github.com/mahdiidarabi/tss-lib/v2 v2.1.0
     ```
2. **Repo layout.** Kept the plan's nested layout: this repo
   (`tss-distributed-wallet`) is the umbrella project;
   `walletapp/` is the Go module inside it (module path
   `github.com/mahdiidarabi/tss-wallet`), matching plan §5.
3. **JSON columns.** The plan's data model (§6) has a few `jsonb` columns
   (`jobs.request`, `jobs.result`, `sessions.peers`). Originally used
   `gorm.io/datatypes.JSON`, but that package's own `go.mod` requires
   mysql/sqlserver/sqlite drivers for its test suite, one of which
   transitively needs a Go toolchain (1.25) this sandbox couldn't download
   (network-blocked `golang.org/toolchain` fetch). Replaced with a ~30-line
   custom type `models.JSON` (`internal/models/json.go`) implementing
   `sql.Scanner`/`driver.Valuer`/`GormDataType() string {"jsonb"}` — same
   behavior, zero extra dependencies.
4. **UUID primary keys.** Plan's tables use `uuid pk`. Rather than relying
   on Postgres' `gen_random_uuid()` (needs the `pgcrypto` extension enabled
   ahead of time), primary keys are plain `string` columns filled by a
   `BeforeCreate` GORM hook (`internal/models/uuid.go`,
   `github.com/google/uuid`). `Session.ID` is the one exception — it's
   always coordinator-assigned per plan §6.2, so it has no `BeforeCreate`.
5. **Coordinator enablement default.** Went with the plan's bolded default
   (§15 item 1): `COORDINATOR_ENABLED=true` on all three nodes in
   docker-compose (fully symmetric).
6. **Postgres topology.** Went with the plan's bolded default (§15 item 8):
   one Postgres container, three databases (`node0`/`node1`/`node2`),
   created by `deploy/initdb/init-multi-db.sh`.
7. **gin version pin.** `gin-gonic/gin@latest` requires Go ≥1.25, which this
   sandbox can't toolchain-download. Pinned to `gin@v1.10.0`, which builds
   under the module's declared `go 1.23`.

### Files added

```
walletapp/
├── go.mod, go.sum                        # module github.com/mahdiidarabi/tss-wallet, go 1.23
├── cmd/node/main.go                      # boots party server (:9000) + optional coordinator server (:8080)
├── internal/
│   ├── config/config.go                  # env loading: SELF_INDEX, PEERS, INTERNAL_TOKEN,
│   │                                      #   PARTY_ENC_KEY, DB_DSN, COORDINATOR_ENABLED,
│   │                                      #   ADMIN_USER/PASS, LISTEN_PARTY, LISTEN_COORD
│   ├── peers/
│   │   ├── registry.go                   # Peer{Index,BaseURL}; ParsePeers/Find/Others
│   │   └── client.go                     # bearer-authed CheckHealth(ctx, peer) via GET /health
│   ├── db/db.go                           # gorm.Open(postgres) + AutoMigrate over all models
│   ├── models/
│   │   ├── registry.go                   # Peer, Wallet, MnemonicPubkey, Account, Job (public/registry tables, plan §6.1)
│   │   ├── secret.go                      # MyMnemonic, ChildKey, KeyShare, PreParams, Session (secret tables, plan §6.2)
│   │   ├── json.go                        # models.JSON jsonb column type (see decision #3 above)
│   │   └── uuid.go                        # assignUUID() helper for BeforeCreate hooks
│   ├── partysvc/
│   │   ├── api.go                         # gin router, bearer-auth middleware, GET /health
│   │   └── service.go                     # Service{Cfg,DB}; Healthy() pings the DB
│   └── coordinator/
│       └── api.go                         # gin router, GET /health only so far — /api/*,
│                                           #   GoAdmin land in later milestones (§9.2, §10)
└── deploy/
    ├── docker-compose.yml                 # postgres + node0/1/2, ports 9000-9002 / 8080-8082
    ├── Dockerfile                         # multi-stage build of cmd/node
    ├── initdb/init-multi-db.sh            # creates node0/node1/node2 databases
    └── .env.example                       # POSTGRES_*, INTERNAL_TOKEN, PARTY_ENC_KEY_{0,1,2}, ADMIN_*
```

`internal/tssruntime/`, `internal/coordinator/{orchestrator,admin}.go`, and
`internal/crypto/*` from the plan's full repo layout (§5) are **not created
yet** — deliberately, to avoid empty stub files. They land in Milestones
2-9 when there's real logic to put in them.

### What's implemented vs. stubbed

- **Implemented and working:** env config loading + validation, peer
  registry parsing, boot-time peer health pings (best-effort, logs only),
  GORM models for all 10 tables in plan §6, `AutoMigrate`, party-role
  `/health` (bearer-token gated), coordinator-role `/health` (open),
  graceful shutdown on SIGINT/SIGTERM.
- **Not implemented yet:** everything under §9.1 besides `/health`
  (wallets/mnemonics/children/accounts/sessions/tss-message), all of §9.2
  (`/api/*`, GoAdmin), all of §11/§12 (two-phase orchestration, recovery),
  and all of the crypto core (§8).

### How it was tested

Docker Desktop's daemon wasn't reachable from this sandbox, so instead of
`docker compose up`, tested by running the compiled binary directly against
the already-running local Homebrew Postgres 14 instance:

```bash
psql -d postgres -c "CREATE DATABASE node0_test;"

cd walletapp
SELF_INDEX=0 \
PEERS="0@http://localhost:9000,1@http://localhost:9001,2@http://localhost:9002" \
INTERNAL_TOKEN="testtoken123" \
PARTY_ENC_KEY="Qe/BMX5ApT6OjebTekwlcAgwrzM8Kw+htub4YRUJlRk=" \
DB_DSN="postgres://mahdi@localhost:5432/node0_test?sslmode=disable" \
COORDINATOR_ENABLED=true \
ADMIN_USER=admin \
ADMIN_PASS=testpass \
LISTEN_PARTY=":9000" \
LISTEN_COORD=":8080" \
go run ./cmd/node
```

Results:
- Boot log showed the two (unstarted) peers logged as connection-refused —
  confirms boot-time peer health checks run and fail soft rather than
  crashing the node.
- `GET http://localhost:9000/health` with
  `Authorization: Bearer testtoken123` → `200 {"self_index":0,"status":"ok"}`.
- Same request **without** the header → `401`.
- `GET http://localhost:8080/health` (coordinator role) → `200`.
- `psql -d node0_test -c '\dt'` showed all 10 expected tables:
  `accounts, child_keys, jobs, key_shares, mnemonic_pubkeys, my_mnemonics,
  peers, pre_params, sessions, wallets`.
- Inserted 3 rows into `peers` (party_index/base_url/moniker for
  node0/1/2) and read them back via `SELECT * FROM peers ORDER BY
  party_index` — confirms the registry table's schema and upsert
  (`ON CONFLICT (party_index) DO UPDATE`) work.
- Cleaned up: killed the process, dropped `node0_test`.

`go build ./...` and `go vet ./...` are clean; `gofmt -l .` reports no
files needing formatting.

### Known rough edges to revisit

- Real `docker compose up` (the actual 3-node + postgres flow from the
  plan) has **not** been tested end-to-end in this environment because the
  Docker daemon wasn't reachable — only the equivalent direct-binary path
  above was verified. Worth doing a real compose run once Docker is
  available.
- `go.sum` was populated via `GOFLAGS=-mod=mod go build ./...` rather than
  `go mod tidy`, because `go mod tidy` tries to resolve full test-dependency
  graphs of some transitive deps (e.g. via `gorm.io/driver/postgres`) that
  pull in `github.com/rogpeppe/go-internal@v1.15.0`, which requires Go
  ≥1.25 — another toolchain-download dead end in this sandbox. Functionally
  equivalent for building/running; just don't be surprised `go mod tidy`
  hasn't been run cleanly to completion.

---

## Milestone 2 — Crypto core (not started)

Plan reference: §14 item 2, §8. Highest-risk milestone — needs
`internal/crypto/{mnemonic,derive,deriveu,recover,secretbox}.go` and golden
tests (fixed mnemonic → fixed `u`, child pubkey, `Σ u_i` → known key). This
is also when `github.com/bnb-chain/tss-lib/v2` actually gets added to
`walletapp/go.mod` (see decision #1 above for the exact require/replace
lines to use).
