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

## Milestone 2 — Crypto core (done)

Plan reference: §14 item 2, §8.

Implemented `internal/crypto/`:
- `mnemonic.go` — `Scheme` type (`ecdsa`/`eddsa`), `ValidateScheme`,
  `ValidateMnemonic` (BIP39 checksum via `tyler-smith/go-bip39`), `Seed`,
  `MasterPubkey` (depth-0/un-derived key's compressed-hex pubkey — the
  `my_mnemonics.master_pubkey` "integrity anchor" from §6.2).
- `derive.go` — hand-rolled BIP32 (secp256k1, path `m/44'/60'/0'/0/i`) and
  SLIP-0010 (ed25519, path `m/44'/501'/i'`, hardened-only) child-key
  derivation. secp256k1 scalar math uses
  `github.com/decred/dcrd/dcrec/secp256k1/v4` directly (not a full BIP32
  library — plan §5 said "secp256k1 ops via tss-lib crypto + btcec", and
  CKDpriv is simple enough to implement directly against the curve lib).
  ed25519 pubkey comes from stdlib `crypto/ed25519.NewKeyFromSeed`.
- `deriveu.go` — `DeriveU` implementing §8's spec exactly (SHA-256 of
  `"tss-u|"+scheme+"|"+k`, force bit 250 to 1, clear bits 251-255 → bitLen
  is always exactly 251).
- `secretbox.go` — `DecodeEncKey` (validates `PARTY_ENC_KEY` decodes to
  32 bytes), AES-256-GCM `Encrypt`/`Decrypt` (nonce prepended to
  ciphertext).

**Decision:** "master pubkey" isn't explicitly defined by the plan beyond
"integrity anchor" — interpreted as the pubkey of the BIP32/SLIP-0010
*master* node (depth 0, before any path derivation), since that's the
standard, unambiguous concept both derivation schemes already have built
in. Recomputing it from freshly-supplied words is how `POST
.../children` later detects "wrong mnemonic supplied" (see Milestone 3).

**Golden tests** (`internal/crypto/deriveu_test.go`): fixed test mnemonics
→ `DeriveU` is deterministic across calls, always bitLen 251, differs
across child index and across mnemonic; `MasterPubkey` deterministic and
differs across mnemonics; secretbox round-trips. `go test
./internal/crypto/...` passes for both `ecdsa` and `eddsa`.

**tss-lib fork still not added** to `go.mod` — `DeriveU` only needs
`math/big` + `crypto/sha256`, not tss-lib itself. tss-lib is needed
starting Milestone 4 (actually running `LocalParty` keygen with
`SetDeterministicU`); the require/replace lines from Milestone 1's log
still apply then.

**New dependencies:** `github.com/tyler-smith/go-bip39 v1.1.0`,
`github.com/decred/dcrd/dcrec/secp256k1/v4 v4.0.1` (pulled in transitively
already; promoted to direct). Note: `github.com/btcsuite/btcd/btcec/v2`
was added at first (per the plan's wording) then dropped — ended up using
`decred/dcrec/secp256k1/v4` directly instead and btcec was never actually
imported.

---

## Milestone 3 (partial) — Party role: wallets + mnemonics + feed (done)

Plan reference: §14 item 3, §9.1. Implemented the three party-role
endpoints needed for wallet/mnemonic/children management (accounts,
sessions, and `/tss/message` are **not** part of this — those need the TSS
runtime, Milestone 4+):

- `internal/partysvc/wallets.go` — `POST /wallets`: validates
  scheme/min_signers/total_parties/peers-length, checks `self_index`
  matches this node's own `SELF_INDEX` (rejects misdirected fan-out
  calls), `FirstOrCreate`s the `Wallet` row (idempotent — conflicting
  re-creation with different params is a 409).
- `internal/partysvc/mnemonics.go` — `POST
  /wallets/:wallet/mnemonics`: validates the wallet exists and the
  scheme matches, validates the BIP39 mnemonic, computes and stores only
  `MasterPubkey` in `my_mnemonics` (words touch this handler and nothing
  else). Re-registering the same name with different words is a 409;
  same words is idempotent.
- `internal/partysvc/children.go` — `POST
  /wallets/:wallet/mnemonics/:mnemonic/children`: **re-derives the master
  pubkey from the supplied mnemonic and compares it to the stored
  anchor** — a wrong mnemonic is rejected with 400 before anything is
  derived/stored. For each index in `[from_index, from_index+count)`,
  derives the child pubkey + `u_i`, encrypts `u_i` with `PARTY_ENC_KEY`,
  stores a `ChildKey` row. Already-derived indices are idempotent
  (re-verifies the pubkey matches rather than re-deriving blindly).

`internal/config/config.go` now decodes+validates `PARTY_ENC_KEY` at boot
(`crypto.DecodeEncKey`) into `Config.EncKey []byte`, so a bad key fails
fast at startup rather than on the first children-generation call.

`internal/peers/registry.go`'s `Peer` struct gained `json:"index"` /
`json:"base_url"` tags to match the plan's wire format; `client.go`
gained a generic `PostJSON(ctx, peer, path, reqBody, respBody)` used by
the coordinator fan-out (Milestone 9 section below).

---

## Milestone 9 (partial) — Admin UI for Wallets/Mnemonics/Children (done)

Plan reference: §14 item 9, §9.2, §10. **Scope note:** the plan specifies
GoAdmin as the admin framework, planned for *after* sessions/signing/
recovery exist (Milestones 5-8). The user explicitly asked to be able to
create a wallet/mnemonic/children through an admin panel now, well before
those milestones. Asked the user how to reconcile this; chose **a minimal
custom `html/template` UI now**, not real GoAdmin, because:
- GoAdmin is a heavyweight framework (own auth tables, template themes,
  code generators) with unverified compatibility in this sandbox.
- Its auto-CRUD doesn't fit Mnemonics/Children anyway — the plan itself
  calls these "action pages" (words are transient, never a DB column),
  not table editors.
- It's swappable later: the UI calls into `coordinator.Service` methods
  that are independent of how the UI renders.

**`internal/coordinator/orchestrator.go`** — the fan-out logic. The
coordinator always addresses peers over HTTP through the registry,
*including itself* (its own index has a real `base_url` in `PEERS` too)
— no special-cased in-process shortcut for "self". Three operations, each
returning a **per-peer outcome list** rather than aborting on first
failure, so partial success is visible:
- `CreateWallet` — fans `POST /wallets` out to *every* peer in the
  registry (each gets its own correct `self_index`).
- `RegisterMnemonic(walletName, mnemonicName, entries)` — relays each
  `{party_index, mnemonic}` entry to that party's own `POST
  .../mnemonics`, then mirrors the returned pubkey into this node's local
  `mnemonic_pubkeys` registry table. **Decision:** entries don't have to
  cover all N parties at once — registering a subset now and the rest
  later is allowed (the plan's wire schema is just a list; nothing
  requires full coverage).
- `GenerateChildren(walletName, mnemonicName, fromIndex, count, entries)`
  — same relay pattern for `POST .../children`; same partial-entries
  flexibility.

**`internal/coordinator/apihandlers.go`** — JSON `/api/wallets`,
`/api/wallets/:wallet/mnemonics`, `/api/wallets/:wallet/mnemonics/:mnemonic/children`
per plan §9.2, all thin wrappers over the orchestrator.

**`internal/coordinator/admin.go` + `templates.go`** — HTML pages under
`/admin`, gated by `gin.BasicAuth` using `ADMIN_USER`/`ADMIN_PASS` (already
required at boot when `COORDINATOR_ENABLED=true`, per Milestone 1):
- `GET/POST /admin/wallets` — list + create-wallet form.
- `GET /admin/wallets/:name` — wallet detail: registered mnemonics table
  (name, party, master pubkey, link to generate children) + a
  register-mnemonic form with one textarea per configured peer (blank =
  skip that party).
- `POST /admin/wallets/:name/mnemonics` — registers, renders a per-party
  result table.
- `GET/POST /admin/wallets/:name/mnemonics/:mnemonic/children` —
  from_index/count form + one textarea per peer; renders per-party
  derived `{index, pubkey}` tables.

Templates are plain Go string constants parsed with `html/template`
(auto-escaping), not `go:embed`'d files — deliberately not composed from a
shared layout (see comment in `templates.go`: with only a handful of
pages, avoiding html/template's global-template-name collisions was
simpler than solving them).

**Bug found and fixed during testing:** `models.Peer.PartyIndex` is an
`int` primary key with legitimate value `0` (party index 0). GORM's
default behavior for an integer primary key treats a Go zero value as
"let the DB auto-generate it," so `db.SeedPeers`'s batch upsert silently
tried to insert `DEFAULT` for party 0 instead of `0`, and — because two
rows in the same multi-row `INSERT ... ON CONFLICT` ended up targeting
the same conflict key — Postgres rejected the whole statement with
`ON CONFLICT DO UPDATE command cannot affect row a second time`. Fixed by
adding `autoIncrement:false` to the gorm tag
(`internal/models/registry.go`). Generalizable lesson: any GORM model
with an integer primary key that can legitimately be `0` needs this tag.

### How it was tested

Docker still wasn't usable in this sandbox, so ran 3 real node processes
directly (not the single-node test from Milestone 1) against 3 local
Postgres databases (`node0_test`/`node1_test`/`node2_test`), full 3-party
setup with distinct `PARTY_ENC_KEY`s, `COORDINATOR_ENABLED=true` only on
node0:

1. Confirmed all three `/health` endpoints and the coordinator `/health`.
2. `curl -u admin:testpass -X POST /admin/wallets` with
   `name=wallet-1&scheme=ecdsa&min_signers=2&total_parties=3` → result
   page showed all 3 parties `ok`; verified independently via `psql` that
   `wallet-1` exists identically in all three databases.
3. Generated 3 fresh random BIP39 mnemonics (one throwaway `go run`
   script using `bip39.NewEntropy`/`NewMnemonic`) and registered them as
   `mnemonic-1` via the admin form (`mnemonic_0`, `mnemonic_1`,
   `mnemonic_2` fields) — all 3 succeeded with **different** master
   pubkeys (as expected: distinct words). Verified via `psql` that each
   party's own `my_mnemonics` table has only its own mnemonic's pubkey,
   and node0's `mnemonic_pubkeys` registry table mirrors all three —
   confirming words never leave the party that owns them.
4. Generated 5 children (`from_index=0&count=5`) for all 3 parties via
   the admin form — all succeeded with 5 distinct pubkeys per party.
   Verified via `psql` that each party's `child_keys` table has 5 rows
   with 60-byte `enc_u` blobs (12-byte GCM nonce + 32-byte `u` + 16-byte
   tag, as expected).
5. **Cryptographic round-trip check**, not just HTTP-success: pulled one
   `enc_u` blob out of `node0_test` via `psql`, decrypted it with
   `crypto.Decrypt` and node0's key in a throwaway `go run` script inside
   the module (had to live under `walletapp/` — Go's `internal/` import
   rule blocks access from outside the module), and confirmed it exactly
   equals `crypto.DeriveU(mnemonic0, 0, "ecdsa")` recomputed independently
   — both as raw bytes and bitLen 251. This is the actual proof the
   pipeline is correct, not just that the HTTP calls didn't error.
6. Verified failure paths: generating children with the wrong mnemonic
   words returns the integrity-anchor 400 (not a wrong/garbage result);
   hitting `/admin/wallets` with no auth or the wrong password returns
   401.
7. Cleaned up: killed all 3 processes, confirmed all ports refuse
   connections, dropped all 3 test databases.

`go build ./...`, `go vet ./...`, `go test ./...` (includes the
Milestone 2 golden tests) all clean; `gofmt -l .` empty. Removed an
unused `github.com/btcsuite/btcd/btcec/v2` requirement that `go build
-mod=mod` had demoted to indirect but not deleted (full `go mod tidy`
still doesn't complete in this sandbox — see Milestone 1's known rough
edges).

### Known rough edges to revisit

- Still no real `docker compose up` test (Docker daemon unreachable in
  this sandbox) — every test so far has been direct `go run ./cmd/node`
  processes against local Postgres. Worth doing once Docker is available,
  to catch anything compose/Dockerfile-specific.
- `go mod tidy` still doesn't complete cleanly in this sandbox (see
  Milestone 1). Dependencies are correct and minimal, just not
  tidy-verified.
- The admin UI has no CSRF protection and no session/cookie auth (just
  HTTP Basic on every request) — acceptable for a single-operator MVP
  behind a private network, but worth revisiting before any real
  deployment.
- `RegisterMnemonic`/`GenerateChildren` allow partial entries (not all N
  parties at once) by design (see decision above) — but nothing yet
  prompts the operator that an account/keygen later will fail until every
  party has both a mnemonic and however many children indices it needs.
  That gap closes naturally once Milestone 4-5 (accounts/keygen) exist
  and can report readiness per party.

---

## Cross-cutting — Junior-friendly code style pass + README (done)

Not a plan milestone — a project-wide policy change the user requested:
they are **not a senior Go developer**, so the codebase must optimize for
being readable by a junior developer over performance or DRY-ness, even
at the cost of duplication. Recorded as a locked decision + new §2.1 in
`documents/IMPLEMENTATION_PLAN.md` (read that section for the actual
rules — duplication over abstraction, no boolean-`switch`, no GORM
struct-based `Where(...)`, name every request/response shape, comment
the *mechanism* not just the intent). All code written in this session
and the prior one was revisited against those rules:

- **Every `switch { case boolean-expr: }` rewritten to plain
  `if`/`else if`/`else`** — `internal/partysvc/children.go`,
  `internal/partysvc/mnemonics.go`, `cmd/node/main.go`. Also split
  `children.go`'s `deriveAndStoreChild` into two functions
  (`deriveAndStoreChild` + `storeNewChild`) so neither reads as one long
  function with several unrelated cases packed into it.
- **`internal/partysvc/wallets.go`'s `handleCreateWallet` no longer uses
  `s.DB.Where(models.Wallet{Name: req.Name}).FirstOrCreate(&wallet)`.**
  Rewritten as an explicit "look it up (reusing the existing `findWallet`
  helper), then either Create or compare" — partly for readability, partly
  because struct-based `Where(...)` is the exact GORM footgun (silently
  drops zero-valued fields from the query) that already caused the
  `PartyIndex` bug logged in Milestone 9 above; avoiding the pattern
  everywhere removes a whole bug class, not just style noise.
- **Named every anonymous inline `struct{...}{...}` in the coordinator
  package.** New file `internal/coordinator/wire.go` holds the named
  wire types the orchestrator sends to/receives from peers
  (`peerCreateWalletRequest`, `peerRegisterMnemonicRequest/Response`,
  `peerGenerateChildrenRequest/Response`); `apihandlers.go` gained a
  shared `apiEntry{PartyIndex, Mnemonic}` type instead of two duplicated
  anonymous `[]struct{...}` field declarations.
- **Heavy explanatory comments added**, especially to the parts of the
  codebase that lean on Go idioms or crypto concepts a newcomer likely
  hasn't seen: `internal/crypto/derive.go` (BIP32/SLIP-0010 rewritten
  with a full plain-English walkthrough of master keys, chain codes,
  hardened vs. non-hardened derivation, and why `ModNScalar` arithmetic
  is needed — logic unchanged, comments only), `internal/models/json.go`
  and `uuid.go` (why `Scan`/`Value`/`GormDataType`/`BeforeCreate` are
  called automatically, with no visible call site — Go's implicit
  interface satisfaction), `internal/peers/client.go` (`defer`, why
  `PostJSON` takes `any` and why `respBody` must be a pointer),
  `cmd/node/main.go` (what `go serve(...)` actually does, what
  `signal.NotifyContext` + `<-ctx.Done()` mean, why `defer` is used
  twice), `internal/coordinator/templates.go` (an `html/template` syntax
  primer: `{{range}}`, `{{if}}`, `{{$.Foo}}`, auto-escaping,
  `template.Must`), `internal/partysvc/api.go` and `coordinator/api.go`
  (what a Gin middleware is, what `gin.BasicAuth` actually gates),
  `internal/config/config.go` (a from-scratch explanation of Go's
  `(value, error)` return convention, since nearly every function in the
  codebase follows it).
- **No behavior changes** — every rewrite was re-verified against the
  same 3-node manual test from Milestone 9 (wallet create + idempotent
  re-create + conflicting re-create → 409, mnemonic registration with
  distinct per-party pubkeys, children generation + idempotent
  re-generation producing the exact same 5 pubkeys with no duplicate
  rows, wrong-mnemonic rejection, missing/wrong admin-auth rejection).
  `go build`, `go vet`, `go test ./...`, and `gofmt -l .` all clean
  afterward.

**`README.md`** (repo root) rewritten from a one-line stub into a proper
front door: a plain-language abstract of what the project is and why it's
built the way it is, a project layout map, Docker and no-Docker
"how to run it" instructions (the no-Docker path is the one actually
exercised so far — Docker still isn't available in this environment, see
Milestone 1's rough edges), and a "how to test each module" section
covering the crypto package's automated tests, `go build`/`vet`/`gofmt`,
health-check curl commands, and the full copy-pasteable
wallet → mnemonic → children curl walkthrough with the exact commands
used above, including the on-purpose failure cases. Written for the same
"junior developer" audience as the code itself — concrete, copy-pasteable
commands rather than abstract descriptions.

---

## Rework — Local-words mnemonic flow + per-node admin (done)

A design change the user requested after reviewing the earlier build. The
old flow had the coordinator **relay each party's words** to that party
(and mirror the returned pubkeys). The user (correctly) called relaying
words the worst part of that design and asked for words to be entered on
each party's own admin panel, never passing through the coordinator. This
resolves the critical `/api` no-auth finding's blast radius too. Confirmed
scope with the user: single **wallet** MVP, so the `PEERS`-env peer
registry stays (no DB-backed live registry), but the mnemonic flow is
reworked.

### The new model (also written into IMPLEMENTATION_PLAN.md §7, §9, §10)

Setup splits into a fan-out phase (no words) and a local phase (words):

1. **Create wallet** — coordinator fans out to every party (unchanged).
2. **Create mnemonic MODEL** — coordinator fans out `{name, scheme}` only:
   an empty slot, **no words, no pubkey**. New concept.
3. **Register words** — each party, on its OWN admin, in-process; computes
   and stores only its own public key. Never relayed. Populates the model's
   `master_pubkey`.
4. **Generate children** — each party, on its OWN admin, in-process
   (unchanged logic; no longer relayed). Requires the model to be
   registered first (words must match the stored pubkey).

### Decisions made

1. **Admin panel decoupled from the coordinator role.** The `:8080` admin
   server now runs on **every** node (previously only when
   `COORDINATOR_ENABLED`). `COORDINATOR_ENABLED` now only gates the
   *orchestration* routes (fan-out create-wallet / create-mnemonic-model,
   and `/api`). A party-only node gets a local-only admin. `ADMIN_PASS` is
   now required on every node (config fails closed if missing).
2. **Package `coordinator` renamed to `admin`** (`internal/admin/`), since
   it now serves every node's admin panel, not just coordinators — the old
   name was misleading. `admin.Service` holds a `*partysvc.Service` and
   calls it in-process for local actions; it holds a `peers.Client` for
   fan-out.
3. **`/api` now behind admin basic-auth** — closes the no-auth hole found
   in the earlier aggressive-testing pass. `/api` is coordinator-only and
   has no words-carrying endpoint at all now.
4. **`mnemonic_pubkeys` model/table removed.** It only ever existed to
   mirror relayed pubkeys; with no relay it's dead. Each party's pubkey
   lives only on that party (its `my_mnemonics` row). Left a comment in
   `models/registry.go` explaining the removal and that a future read-only
   cross-party pubkey overview could re-add a *pull* (never words). Table
   count dropped 10 → 9.
5. **`docker-compose` topology changed** to demonstrate the split: node0
   `COORDINATOR_ENABLED=true` (master), node1/node2 `false` (party-only,
   each with its own local admin). All three still need `ADMIN_PASS`.

### Code shape

- `partysvc` is now the single source of business logic, exposed two ways
  (HTTP on :9000, and in-process to the admin): methods `CreateWallet`,
  `CreateMnemonicModel`, `RegisterWords`, `GenerateChildren`, plus
  `FindWallet`/`ListWallets`/`ListMnemonicModels` reads. Handlers are thin.
  Introduced sentinel errors (`ErrBadInput`/`ErrNotFound`/`ErrConflict`) +
  a `statusFor(err)` mapper so one method serves both an HTTP caller (needs
  a status code) and the admin UI (needs a message).
- Party endpoints: `POST /wallets` and `POST /wallets/:w/mnemonics` (empty
  model) are fan-out targets; `POST .../register` (new) and `.../children`
  are local (also reachable directly for scripting; coordinator never calls
  them).
- `models.MyMnemonic.MasterPubkey` is `""` until registered;
  `IsRegistered()` helper drives the admin templates ("registered" vs
  "register words" link).
- Admin templates rewritten: single-party word boxes (this node's own
  words) instead of one-box-per-peer; orchestration forms shown only
  `{{if .IsCoordinator}}`.

### How it was tested (single node + a party-only node)

Ran one node (coordinator+party) against a fresh Postgres DB and walked the
whole flow with `curl` against the admin panel:
- Created wallet (1-of-1) and mnemonic model → verified via `psql` the
  model row exists with **empty** `master_pubkey`.
- Tried generating children *before* registering → correctly rejected
  ("register words ... first").
- Registered words locally → `master_pubkey` populated (got the
  well-known `03d902f3…` pubkey for the standard test mnemonic, a good
  correctness signal).
- Generated 5 children locally → 5 rows with 60-byte `enc_u` blobs.
- Wrong words to children → 400 integrity rejection; wrong words to
  re-register → 409 conflict.
- `/api/wallets` with no auth → **401** (the vuln is closed); with auth →
  200.
- Booted a **second** node with `COORDINATOR_ENABLED=false`: confirmed
  `admin panel listening ... (party-only)`, that `POST /admin/wallets` and
  `POST /api/wallets` return **404** (orchestration absent) while `GET
  /admin/wallets` returns 200 (local admin present), and the page tells the
  operator it's a party.
- No panics in any log. `go build`/`vet`/`test`/`gofmt` all clean.

README's single-node walkthrough and 3-node "how to test" section were
rewritten for the new two-phase flow (create model → register words per
party on its own port → generate children per party).

### Known rough edges (unchanged / new)

- The master has **no cross-party view** of which parties have registered
  (by design — full independence). A read-only status overview that GETs
  public keys (never words) is a possible later addition; noted in the plan
  §9.2/§10.
- The TOCTOU races and unbounded-`count` findings from the aggressive-test
  pass are **still present** (not in scope for this rework). Registration
  is now local so its race is less likely to be hit concurrently, but the
  pattern is unchanged.
- Still no real `docker compose up` test (no Docker daemon in this
  environment); `go mod tidy` still doesn't complete cleanly (see
  Milestone 1). Both unchanged.

---

## Next: Milestone 4 — TSS runtime + transport (not started)

Plan reference: §14 item 4. This is where
`github.com/bnb-chain/tss-lib/v2` actually gets added to `walletapp/go.mod`
(see Milestone 1's decision #1 for the exact require/replace lines) and
`internal/tssruntime/{party,keygen,signing,transport,router}.go` get
built: party wrapper, peer-registry-routed `/tss/message`, proving a local
n-party ECDSA keygen with deterministic `u` (fed from the `ChildKey.EncU`
values Milestone 3 already produces).
