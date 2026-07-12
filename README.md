# tss-distributed-wallet

A functional distributed wallet based on TSS (Threshold Signature Scheme).

> **New to this codebase?** It's written to be readable by a junior Go
> developer, on purpose — see `documents/IMPLEMENTATION_PLAN.md` §2.1. When
> in doubt, the code favors being obvious over being clever or efficient.

## What this is (abstract)

This is a **recoverable, per-wallet-configurable threshold-signature
wallet**. In plain terms: instead of one server holding one private key
(a single point of failure and a single juicy target), the private key is
**split across several independent "nodes"**, and a configurable minimum
number of them (`m` out of `n`, e.g. "any 2 of these 3 nodes") have to
cooperate to produce a signature. No single node ever holds, or even sees,
the whole private key.

A few things make this project's approach specific:

- **Symmetric nodes, one binary.** Every node runs the exact same program.
  Every node is always a "party" (it holds a slice of key material and
  takes part in signing). Any node can *additionally* act as
  "coordinator" for a given operation — the one that tells the others
  "let's create an account" or "let's sign this" — so there's no single
  node the whole system depends on being up.
- **Recoverable by design.** Each node's share of the key is derived
  deterministically from that node's own BIP39 mnemonic (a normal 12/24
  word seed phrase) plus a small amount of public bookkeeping. If you
  collect all `n` nodes' mnemonics later, you can reconstruct the full
  private key from scratch — even if every node's database is gone. This
  works thanks to a small, deliberate patch
  (`SetDeterministicU`) to the underlying
  [tss-lib](https://github.com/mahdiidarabi/tss-lib) library, which
  normally uses non-reproducible randomness at this step.
- **Both ECDSA (secp256k1) and EdDSA (ed25519)**, chosen per wallet.
- **Words are never stored.** A mnemonic's words only ever pass through
  memory, for exactly two operations (registering it, and generating child
  keys from it); only its public key is ever written to a database.
- **Everything else at rest is encrypted** (AES-256-GCM), including each
  node's derived key material and, eventually, its TSS key shares.

The full design — terminology, architecture, API contracts, the exact
crypto spec — lives in `documents/IMPLEMENTATION_PLAN.md`.
`documents/IMPLEMENTED.md` is a running log of what has actually been
built so far, milestone by milestone, including decisions made, bugs
found and fixed, and exactly how each milestone was tested — read that
first if you're picking this project back up after a break.

## Project layout

```
documents/
  IMPLEMENTATION_PLAN.md   the design doc / spec
  IMPLEMENTED.md           running log of what's actually built + how it was tested
walletapp/                 the Go module — this is where all the code lives
  cmd/node/                the one binary; every node runs this
  internal/
    config/                reads/validates environment variables at boot
    peers/                 the peer registry (who the other nodes are) + an HTTP client for talking to them
    crypto/                mnemonic -> seed -> key derivation -> encryption at rest
    models/                database table definitions (GORM)
    db/                    opens the database, runs migrations
    partysvc/               the "party" HTTP API every node always runs (:9000)
    admin/                  the admin web UI (:8080), runs on every node; fan-out actions only when COORDINATOR_ENABLED=true
  deploy/                  docker-compose.yml + Dockerfile + Postgres init scripts
```

## What's working right now

- A node boots, reads its config, connects to Postgres, migrates its
  tables, and serves `GET /health`.
- The coordinator can create a **wallet** and an empty **mnemonic model**
  and fan each out to every node. Then each party, on its **own** admin
  panel, registers its **own** mnemonic words (populating only its public
  key) and generates any number of **child keys** ("the feed") — locally,
  with its words never leaving that node. Every node runs an admin web UI
  (the coordinator's also has the fan-out actions).
- The actual multi-party signing ceremony (TSS keygen/signing) is **not
  built yet** — see `documents/IMPLEMENTED.md` for exactly where things
  stand and what's next.

## Prerequisites

- Go 1.23+ (`go version` to check)
- PostgreSQL, either via Docker or installed locally
- `curl` (for the manual testing commands below) — or just a web browser
  for the admin UI

## Running one node manually (quickest way to test)

If you just want to poke at the system — check a health endpoint, create a
wallet, register a mnemonic, generate some children, and look at what
landed in the database — you don't need three nodes or Docker. A single
node can be its own entire "1-of-1" registry: it's a degenerate threshold
(no real distributed-security property, since there's only one party),
but it exercises every code path exactly the same way a real multi-node
setup does.

### 1. Find your Postgres username and create a database

```bash
psql -d postgres -c "SELECT current_user;"   # note this username, you'll need it below
psql -d postgres -c "CREATE DATABASE node0;"
```

### 2. Generate the two secrets this node needs

```bash
openssl rand -base64 32   # this is your PARTY_ENC_KEY
openssl rand -hex 24      # this is your INTERNAL_TOKEN
```

Copy both outputs somewhere — you'll paste them into the command below.

### 3. Start the node (leave this terminal running)

```bash
cd walletapp

SELF_INDEX=0 \
PEERS="0@http://localhost:9000" \
INTERNAL_TOKEN="<paste the hex value from step 2>" \
PARTY_ENC_KEY="<paste the base64 value from step 2>" \
DB_DSN="postgres://<your-username>@localhost:5432/node0?sslmode=disable" \
COORDINATOR_ENABLED=true \
ADMIN_USER=admin \
ADMIN_PASS="dev-password" \
LISTEN_PARTY=":9000" \
LISTEN_COORD=":8080" \
go run ./cmd/node
```

`PEERS` here lists only itself (`0@http://localhost:9000`) — for a single
node, party 0 *is* the whole registry. You should see log lines ending in
`party role listening on :9000` and `coordinator role listening on
:8080`. Leave it running and do everything else in a second terminal.

### 4. Check its health

```bash
curl http://localhost:9000/health -H "Authorization: Bearer <your INTERNAL_TOKEN>"
# -> {"self_index":0,"status":"ok"}

curl http://localhost:8080/health
# -> {"self_index":0,"status":"ok"}
```

### 5. Create a wallet

Since it's one node, this has to be a **1-of-1** wallet
(`min_signers=1, total_parties=1`).

Easiest: open **http://localhost:8080/admin/wallets** in your browser,
log in with `admin` / `dev-password`, and use the form (Name: `wallet-1`,
Scheme: `ecdsa`, Min signers: `1`, Total parties: `1`).

Or via curl:
```bash
curl -u admin:dev-password -X POST http://localhost:8080/admin/wallets \
  -d "name=wallet-1" -d "scheme=ecdsa" -d "min_signers=1" -d "total_parties=1"
```

### 6. Create a mnemonic *model* (no words yet)

Registering a mnemonic is deliberately split into two steps (see
`documents/IMPLEMENTATION_PLAN.md` §7). First the **model**: an empty slot
with just a name and scheme, **no words**. On a real multi-node setup the
coordinator creates this and fans it out to every party; here there's only
one node, so it just creates it locally.

Browser: click into `wallet-1` from the wallets list, use the "New
mnemonic model" form (name `mnemonic-1`), submit.

Or via curl:
```bash
curl -u admin:dev-password -X POST http://localhost:8080/admin/wallets/wallet-1/mnemonics \
  -d "name=mnemonic-1"
```

At this point the model exists but has **no public key** — check with
`psql -d node0 -c "SELECT name, master_pubkey FROM my_mnemonics;"` and
you'll see an empty `master_pubkey`.

### 7. Register this node's words (the local, words-only step)

Now the words. This step is **local to this node** — the words are used to
compute and store this node's public key, then discarded. On a multi-node
setup, each party does this on its own admin panel; words never travel to
the coordinator or any other node.

For local testing only (**never use this for anything real** — it's the
most famous public test mnemonic there is), you can use:
`abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about`

Browser: on the wallet page, click "register words" next to `mnemonic-1`,
paste the phrase, submit. (Once registered, that link becomes "generate
children".)

Or via curl:
```bash
curl -u admin:dev-password -X POST http://localhost:8080/admin/wallets/wallet-1/mnemonics/mnemonic-1/register \
  --data-urlencode "mnemonic=abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
```

You'll get back this node's `master public key` — confirming the words
were valid and only their public key was stored.

### 8. Generate many children (local)

Browser: from the wallet page, click "generate children" next to
`mnemonic-1`, set `from_index=0`, `count=10`, paste the **same words
again** (they're never stored, so this step needs them fresh), submit.

Or via curl:
```bash
curl -u admin:dev-password -X POST http://localhost:8080/admin/wallets/wallet-1/mnemonics/mnemonic-1/children \
  --data-urlencode "from_index=0" --data-urlencode "count=10" \
  --data-urlencode "mnemonic=abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
```

Try the wrong words here and you'll get a clear rejection — the words
must match the public key registered in step 7.

### 9. Look at the database directly

In a third terminal (or after stopping curl):
```bash
psql -d node0
```
then:
```sql
\dt                                            -- list the tables
SELECT * FROM wallets;
SELECT wallet_name, name, scheme, master_pubkey FROM my_mnemonics;
SELECT child_index, child_pubkey, length(enc_u) FROM child_keys ORDER BY child_index;
SELECT * FROM peers;                           -- written at boot but never read again — see the note below
```

Worth noticing: `my_mnemonics.master_pubkey` has a value (after step 7)
but there's no `words` column anywhere — that's the "words never
persisted" rule made visible. `child_keys.enc_u` is a binary blob (AES-256-GCM ciphertext,
~60 bytes for a 12-byte nonce + 32-byte `u` + 16-byte tag) — that's the
per-child TSS input, encrypted at rest.

> **Note on the `peers` table:** it's seeded once at boot from `PEERS`
> and never read again afterward — every actual routing decision uses the
> in-memory copy parsed from the `PEERS` env var, not this table. Editing
> a row here does nothing until you restart the node with a different
> `PEERS` value. This is a deliberate scope decision for the current
> single-wallet MVP (see `documents/IMPLEMENTATION_PLAN.md`), not a bug.

When you're done, `Ctrl+C` the running node, and drop the database if you
want a clean slate: `psql -d postgres -c "DROP DATABASE node0;"`.

## Running it with Docker (the intended way)

```bash
cd walletapp/deploy
cp .env.example .env
# edit .env: set real values for POSTGRES_PASSWORD, INTERNAL_TOKEN,
# PARTY_ENC_KEY_0/1/2 (each must be `openssl rand -base64 32`), and ADMIN_PASS
docker compose up --build
```

This starts one Postgres container plus three node containers
(`node0`, `node1`, `node2`), each with its own database, all wired
together via the `PEERS` list. Once it's up:

- Party APIs: `http://localhost:9000`, `:9001`, `:9002`
- Admin UIs (every node runs one): `http://localhost:8080`, `:8081`,
  `:8082`. By default only node0 (`:8080`) is the coordinator (has the
  fan-out actions); node1 and node2 are party-only (local actions only).

**Note:** this exact path (`docker compose up`) has not been exercised in
the environment this project was developed in (no Docker daemon
available there — see `documents/IMPLEMENTED.md`'s "known rough edges").
Everything below it (the actual node code, the admin flow) *has* been
tested thoroughly, just by running the compiled binary directly instead
of through Docker. If `docker compose up` doesn't work first try, that's
the most likely place to look.

## Running three nodes without Docker (what was actually used to test this project)

This is the multi-party version of the single-node walkthrough above —
useful once you've tried that and want to see the fan-out/relay behavior
across genuinely separate nodes. You need a Postgres server reachable
from your machine — a local install (e.g. `brew install postgresql@14`
on macOS) or any Postgres you have credentials for.

**You do not need to clone the repo into three separate directories.**
This is one binary that reads its entire identity from environment
variables — the same `walletapp/` checkout works fine opened in three
terminal tabs, each exporting different `SELF_INDEX`/`DB_DSN`/etc. before
running `go run ./cmd/node`. There's no per-node source code or build
artifact to keep separate.

### 1. Create three databases (one per node)

```bash
psql -d postgres -c "CREATE DATABASE node0;"
psql -d postgres -c "CREATE DATABASE node1;"
psql -d postgres -c "CREATE DATABASE node2;"
```

### 2. Generate the secrets each node needs

```bash
openssl rand -base64 32   # run 3 times, one PARTY_ENC_KEY per node — never reuse one across nodes
openssl rand -hex 24      # once — the shared INTERNAL_TOKEN, same value on every node
```

### 3. Start all three nodes

Open three terminals (or background them, see below), one per node.
Replace `mahdi` with your own Postgres username, and the generated
secrets from step 2. `PEERS` and `INTERNAL_TOKEN` must be **identical**
across all three; `PARTY_ENC_KEY` must be **different** for each.

```bash
cd walletapp

# terminal 1 — node0 (also runs the coordinator/admin UI)
SELF_INDEX=0 \
PEERS="0@http://localhost:9000,1@http://localhost:9001,2@http://localhost:9002" \
INTERNAL_TOKEN="<same-token-on-all-3>" \
PARTY_ENC_KEY="<node0's-own-key>" \
DB_DSN="postgres://mahdi@localhost:5432/node0?sslmode=disable" \
COORDINATOR_ENABLED=true \
ADMIN_USER=admin \
ADMIN_PASS="<pick-a-password>" \
LISTEN_PARTY=":9000" \
LISTEN_COORD=":8080" \
go run ./cmd/node

# terminal 2 — node1 (party-only: its own local admin UI, no orchestration)
SELF_INDEX=1 \
PEERS="0@http://localhost:9000,1@http://localhost:9001,2@http://localhost:9002" \
INTERNAL_TOKEN="<same-token-on-all-3>" \
PARTY_ENC_KEY="<node1's-own-key>" \
DB_DSN="postgres://mahdi@localhost:5432/node1?sslmode=disable" \
COORDINATOR_ENABLED=false \
ADMIN_USER=admin \
ADMIN_PASS="<pick-a-password>" \
LISTEN_PARTY=":9001" \
LISTEN_COORD=":8081" \
go run ./cmd/node

# terminal 3 — node2 (party-only: its own local admin UI, no orchestration)
SELF_INDEX=2 \
PEERS="0@http://localhost:9000,1@http://localhost:9001,2@http://localhost:9002" \
INTERNAL_TOKEN="<same-token-on-all-3>" \
PARTY_ENC_KEY="<node2's-own-key>" \
DB_DSN="postgres://mahdi@localhost:5432/node2?sslmode=disable" \
COORDINATOR_ENABLED=false \
ADMIN_USER=admin \
ADMIN_PASS="<pick-a-password>" \
LISTEN_PARTY=":9002" \
LISTEN_COORD=":8082" \
go run ./cmd/node
```

Every node runs an admin panel (node0 on :8080 with orchestration,
node1 on :8081 and node2 on :8082 with local actions only), so
`ADMIN_PASS` is required on all three. Each node logs which peers it can
reach and which ports it's listening on. Leave all three running.

## How to test each module

### Automated: the crypto module

This is the only package with real unit tests so far (it's also the
highest-risk, most math-heavy part of the codebase — see
`documents/IMPLEMENTATION_PLAN.md` §8 and §2.1 in `IMPLEMENTED.md`):

```bash
cd walletapp
go test ./internal/crypto/... -v
```

What it checks: deriving a key from the same mnemonic twice always gives
the same answer; different child indices give different answers;
different mnemonics give different answers; the derived `u` value is
always exactly 251 bits long (a hard requirement of the underlying
tss-lib fork); and encrypting then decrypting a value gets back exactly
what you put in.

### Automated: everything else

```bash
cd walletapp
go build ./...   # confirms everything compiles
go vet ./...     # catches common mistakes the compiler doesn't
gofmt -l .       # should print nothing — means every file is correctly formatted
go test ./...    # runs the crypto tests above; other packages have no unit tests yet
```

### Manual: is a node alive? (`config`, `peers`, `db`, `partysvc`, `admin`)

With the three nodes running (see above), every party's `/health` needs
the shared bearer token; the coordinator's `/health` doesn't:

```bash
curl http://localhost:9000/health -H "Authorization: Bearer <your-token>"
curl http://localhost:9001/health -H "Authorization: Bearer <your-token>"
curl http://localhost:9002/health -H "Authorization: Bearer <your-token>"
curl http://localhost:8080/health
```

Each should print something like `{"self_index":0,"status":"ok"}`. If a
party's answer is `{"status":"unhealthy", ...}`, its database connection
is the problem — check `DB_DSN`.

### Manual: the full wallet → mnemonic → children flow across 3 nodes

The important idea: **fan-out** actions (create wallet, create mnemonic
model) happen once, on the coordinator (node0, :8080), and reach every
node. **Local** actions (register words, generate children) happen
separately on *each party's own* admin panel (node0 :8080, node1 :8081,
node2 :8082) — words never leave the node they're typed into.

Use a browser (each node's admin at its own port) or `curl` as below.
Passwords are whatever you set as `ADMIN_PASS`.

**1. Create the wallet — on the coordinator (fans out to all 3 nodes):**

```bash
curl -u admin:<pw> -X POST http://localhost:8080/admin/wallets \
  -d "name=wallet-1" -d "scheme=ecdsa" -d "min_signers=2" -d "total_parties=3"
```

3 rows, all "ok". Confirm it landed on every node:

```bash
psql -d node0 -c "SELECT name, min_signers, total_parties FROM wallets;"
psql -d node1 -c "SELECT name, min_signers, total_parties FROM wallets;"
psql -d node2 -c "SELECT name, min_signers, total_parties FROM wallets;"
```

**2. Create the mnemonic model — on the coordinator (fans out, NO words):**

```bash
curl -u admin:<pw> -X POST http://localhost:8080/admin/wallets/wallet-1/mnemonics \
  -d "name=mnemonic-1"
```

Every node now has an empty model. Confirm the `master_pubkey` is blank
everywhere — no words have been registered yet:

```bash
psql -d node0 -c "SELECT name, master_pubkey FROM my_mnemonics;"   # empty
psql -d node1 -c "SELECT name, master_pubkey FROM my_mnemonics;"   # empty
psql -d node2 -c "SELECT name, master_pubkey FROM my_mnemonics;"   # empty
```

**3. Register words — separately on EACH party's own admin.** Each party
uses its **own, different** BIP39 phrase (12/24 words; use throwaway test
mnemonics, never real ones). Note the three different ports — the words go
straight to the owning node and never through the coordinator:

```bash
# party 0's words -> node0's own admin (:8080)
curl -u admin:<pw> -X POST http://localhost:8080/admin/wallets/wallet-1/mnemonics/mnemonic-1/register \
  --data-urlencode "mnemonic=<party 0's words>"
# party 1's words -> node1's own admin (:8081)
curl -u admin:<pw> -X POST http://localhost:8081/admin/wallets/wallet-1/mnemonics/mnemonic-1/register \
  --data-urlencode "mnemonic=<party 1's words>"
# party 2's words -> node2's own admin (:8082)
curl -u admin:<pw> -X POST http://localhost:8082/admin/wallets/wallet-1/mnemonics/mnemonic-1/register \
  --data-urlencode "mnemonic=<party 2's words>"
```

Each returns that node's own (different) `master public key`. Confirm each
node stored only its own:

```bash
psql -d node0 -c "SELECT master_pubkey FROM my_mnemonics;"   # party 0's key
psql -d node1 -c "SELECT master_pubkey FROM my_mnemonics;"   # party 1's key (different)
psql -d node2 -c "SELECT master_pubkey FROM my_mnemonics;"   # party 2's key (different)
```

**4. Generate children — separately on each party's own admin** (same
words again, they're never stored):

```bash
curl -u admin:<pw> -X POST http://localhost:8080/admin/wallets/wallet-1/mnemonics/mnemonic-1/children \
  --data-urlencode "from_index=0" --data-urlencode "count=5" --data-urlencode "mnemonic=<party 0's words>"
curl -u admin:<pw> -X POST http://localhost:8081/admin/wallets/wallet-1/mnemonics/mnemonic-1/children \
  --data-urlencode "from_index=0" --data-urlencode "count=5" --data-urlencode "mnemonic=<party 1's words>"
curl -u admin:<pw> -X POST http://localhost:8082/admin/wallets/wallet-1/mnemonics/mnemonic-1/children \
  --data-urlencode "from_index=0" --data-urlencode "count=5" --data-urlencode "mnemonic=<party 2's words>"
```

Each node stored its own 5 children: `psql -d node0 -c "SELECT
child_index, child_pubkey FROM child_keys;"`.

**Things worth trying that should fail, on purpose:**

```bash
# no credentials -> 401
curl http://localhost:8080/admin/wallets

# a party-only node can't orchestrate: create-wallet isn't mounted -> 404
curl -u admin:<pw> -X POST http://localhost:8081/admin/wallets \
  -d "name=x&scheme=ecdsa&min_signers=1&total_parties=1"

# generating children before registering words -> 400 ("register words ... first")
# supplying WRONG words to register or children -> 400/409 (public key won't match)
curl -u admin:<pw> -X POST http://localhost:8080/admin/wallets/wallet-1/mnemonics/mnemonic-1/children \
  --data-urlencode "from_index=10" --data-urlencode "count=1" \
  --data-urlencode "mnemonic=totally different words that were never registered here"
```

### Cleaning up

```bash
# stop the nodes: Ctrl+C in each terminal, or:
pkill -f "go run ./cmd/node"

# drop the test databases if you want a clean slate next time:
psql -d postgres -c "DROP DATABASE node0;"
psql -d postgres -c "DROP DATABASE node1;"
psql -d postgres -c "DROP DATABASE node2;"
```
