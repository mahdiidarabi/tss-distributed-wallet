# Threshold Signature Wallet — Implementation Plan

> A **recoverable, per-wallet-configurable** threshold-signature (TSS) wallet
> built on this fork of `tss-lib`, which adds `SetDeterministicU` so each party's
> key-generation input `uᵢ` can be derived deterministically from a mnemonic —
> making the whole distributed key **reproducible / recoverable**.
>
> **Topology: symmetric nodes.** One binary runs on every node. Every node is a
> TSS **party**; **any** node can additionally take the **coordinator**
> ("master") role — issue orders (create account / sign) to the others. All
> nodes share a **peer registry** (each other's URLs/IPs) used both for
> coordinator→party orders and for party↔party TSS message exchange.

Written so an implementer (human or a less-capable AI model) can build it step by
step. Remaining judgement calls: [§15 Open items](#15-open-items-to-confirm).

---

## 1. Terminology (read this first)

| Term | Meaning |
|---|---|
| **Node / instance** | One running service. Runs the **single `node` binary**. Has its own DB and its own secrets. A fixed set (e.g. 3). |
| **Party role** | Every node. Participates in TSS keygen/signing; holds secret feed + key shares. |
| **Coordinator role ("master")** | **Any** node, enabled by config. Hosts the admin panel + control API; orchestrates keygen/sign by ordering the peers. Holds **no** peer secrets — only public metadata + the peer registry. |
| **Peer registry** | The list every node holds of all parties: `{index, base_url}` (+ auth material). Same list drives coordinator→party orders **and** party↔party TSS messaging. Includes the node itself. |
| **Wallet** | A **named config container** on every node (e.g. `wallet-1`). Carries its **own `m-of-n` threshold**. `wallet-2` may be a different `m-of-n` on the same nodes. |
| **Mnemonic** | A **named object under a wallet, per party** (e.g. `mnemonic-1`). Each party has its **own distinct** mnemonic. **Only its public key is stored; words are never persisted.** MVP: one mnemonic per wallet. |
| **Child key (the "feed")** | A private key derived from a mnemonic at a child **index**; pre-generated in bulk (supply words → derive N → store encrypted). It is the per-party input `uᵢ` to keygen. |
| **Account** | Result of one TSS keygen for `(wallet, mnemonic, child_index)`. One group public key `Y` (the address); each party stores its share. **Signing acts on an account.** |
| **Session** | A coordinated operation (keygen or sign) run in **two phases**: *prepare/propose → confirm → commit → result*. Each party tracks a status through the lifecycle. Identified by a `session_id` the coordinator generates. |

**Threshold** (`m-of-n`, e.g. 2-of-3): `n = total_parties`, `m = min_signers`,
tss-lib `threshold t = m − 1`. **Keygen needs all `n` parties; signing needs any
`m`.** ("2-of-3, all needed to work together" = all 3 do keygen, any 2 sign.)

---

## 2. Locked decisions

| Topic | Decision |
|---|---|
| Topology | **Symmetric nodes, one binary.** Every node is a party; any node can be coordinator. Shared peer registry. |
| Signature schemes | **Both** ECDSA (secp256k1) **and** EdDSA (ed25519), per wallet |
| Threshold | **Configurable per wallet** (`m-of-n`); example 2-of-3 |
| Deployment | Single VPS via **docker-compose** now; transport abstracted for multi-VPS |
| Seed / recovery | Each party has its **own** mnemonic per wallet. `x = Σ uᵢ`; recovery = all `n` mnemonics + child index + wallet config |
| Words at rest | **Never stored.** Only the mnemonic **public key** persists. Feed & shares stored encrypted. |
| Words delivery | **Direct to the owning party only.** Each party enters its own words on its own admin panel; words are **never** relayed through the coordinator. Setup splits into fan-out (wallet + empty mnemonic model, no words) then local (register words, generate children, per party). See §7. |
| Backend | **Gin** + **GORM** (Postgres) |
| Admin panel | **On every node** (basic-auth). Local secret-management actions always; orchestration (wallet / mnemonic-model fan-out) only when `COORDINATOR_ENABLED`. Minimal `html/template` UI (not GoAdmin). See §10. |
| Transport | **Plain HTTP + shared bearer token** (abstracted for mTLS later) |
| Sign I/O | **Pre-hashed digest in → raw signature out** (`(r,s)` ECDSA, 64-byte EdDSA) |
| Key shares | **Persisted, encrypted** per party (AES-256-GCM) |
| Resharing | **Out of scope for v1** |
| Displayed address | **Compressed public-key hex** (+ curve) |
| Code style | **Optimize for a junior Go developer reading it, not for performance or DRY-ness.** See §2.1. |

---

### 2.1 Code style: readability over cleverness

The person maintaining this code is **not a senior Go developer**. Every
implementer (human or AI) must write code a junior developer can read
top-to-bottom and understand without prior Go-idiom knowledge — **even if
that costs runtime efficiency or produces duplicate code.** When in doubt,
pick the boring, explicit, verbose option.

Concretely:

- **Prefer duplication over abstraction.** Three similar functions that
  are each easy to read beat one generic/parameterized helper that's hard
  to trace. Don't introduce a shared helper, interface, or generic
  (`[T any]`) until the same logic has already been duplicated 3+ times
  *and* the duplication itself is causing real bugs.
- **No `switch` with boolean cases** (`switch { case err != nil: ... }`).
  Use plain `if` / `else if` / `else` chains instead — a junior coming
  from any other language can read `if`, but a conditionless `switch`
  reads like a different construct.
- **No GORM struct-based `Where(SomeModel{Field: x})` queries.** Always
  write the explicit SQL fragment: `Where("column = ?", x)`. Struct-based
  queries silently drop zero-valued fields (an `int` `0`, an empty
  string) from the condition, which is exactly the kind of invisible
  "magic" this project avoids — it already caused one real bug (see
  `documents/IMPLEMENTED.md`, the `PartyIndex` GORM autoIncrement issue).
- **Name every request/response shape.** Don't inline anonymous
  `struct { ... }` literals for JSON bodies inside a function — define a
  small named type next to the handler, even if it's used once. A named
  type is greppable and self-documenting; an anonymous one isn't.
- **Comment the *mechanism*, not just the intent, wherever a Go idiom
  isn't obvious to someone new to the language** — pointer receivers vs.
  value receivers, why a method is never called explicitly (GORM's
  `BeforeCreate` hooks), what `go someFunc()` actually does, what
  `defer` guarantees, why an interface is implemented implicitly
  (`sql.Scanner`/`driver.Valuer`). A comment explaining "GORM calls this
  automatically before every `Create`, you won't find a direct call to
  it" is worth its weight even though it doesn't describe *what* the code
  does.
- **Small, single-purpose functions over dense one-liners** — even if it
  means a few extra lines and a few extra local variables that only get
  used once.
- This rule **outranks "premature abstraction" advice from generic Go
  style guides** for this project specifically. Don't reach for
  `generics`, functional options, reflection, or clever composition here.

---

## 3. The core idea (why this works)

Stock GG18 keygen picks a random `uᵢ` (`ecdsa/keygen/round_1.go:42`). This fork
uses `ui := round.Params().DeterministicU()` (`round_1.go:43`), fed by
`SetDeterministicU` (`tss/params.go:66`).

1. Each party derives `uᵢ` from **its own mnemonic** at a child **index** → keygen
   reproducible; account key `Y` is a function of `(mnemonic₁…ₙ, index, scheme)`.
2. Account private key `x = Σᵢ uᵢ (mod curveN)`. **All `n` mnemonics recover
   `x`** — the recovery module.
3. `SetDeterministicU` rejects `bitLen(u) ∉ [250,252]` (`params.go:67`); we target
   exactly **251 bits** ([§8](#8-deterministic-u-derivation-spec)).

`m` (threshold) governs only how `x` is *shared*, not `x` itself.

---

## 4. Architecture & peer registry

```
        Operator (browser) ──► admin panel on ANY coordinator-enabled node
                                            │
                                            ▼
                              ┌──────────── NODE 0 ────────────┐
                              │ coordinator role (optional)     │
                              │  • GoAdmin  (:8080/admin)       │  ◄── acts as
                              │  • control API (:8080/api)      │      coordinator
                              │ party role (always)             │      for THIS order
                              │  • TSS keygen/sign  (:9000)     │
                              │  • secrets in DB `node0`        │
                              └───────┬─────────────┬───────────┘
                        orders +      │             │  orders + TSS msgs
                        TSS msgs      ▼             ▼
                    ┌──────── NODE 1 ────────┐  ┌──────── NODE 2 ────────┐
                    │ party (+opt. coord.)   │  │ party (+opt. coord.)   │
                    │ :8080 / :9000          │◄►│ :8080 / :9000          │
                    │ secrets in DB `node1`  │  │ secrets in DB `node2`  │
                    └────────────────────────┘  └────────────────────────┘
       Every node holds the SAME peer registry:
         [ {index:0, url:"http://node0:9000"}, {1,"http://node1:9000"}, {2,"http://node2:9000"} ]
```

**Peer registry.** Every node is configured with the full list of parties and
its own index. One list, two uses:
- **Coordinator → party orders** (`/accounts/keygen/start`, `/accounts/sign/start`).
- **Party ↔ party TSS messages** (`/tss/message`), point-to-point + broadcast.

Config (env), identical shape on all nodes:
```
SELF_INDEX=0
PEERS=0@http://node0:9000,1@http://node1:9000,2@http://node2:9000
INTERNAL_TOKEN=<shared bearer for all node-to-node calls>
COORDINATOR_ENABLED=true      # enables :8080 admin+API on this node (any/all nodes)
```
At boot each node parses `PEERS` into `[]Peer{Index, BaseURL}` and can `GET
/health` each peer. Later (multi-VPS) the same registry uses public IPs/hostnames
+ per-peer TLS certs — no logic change.

**Why "any node can be master":** coordinating a keygen/sign needs only the peer
registry + the identifiers `(wallet, mnemonic, index[, digest])`. It never needs
another party's secrets. So whichever node the operator drives becomes the
coordinator for that operation; the others just execute their party role.

Object hierarchy (same shape on every node — public parts replicated, secret
parts local):
```
Wallet (name, scheme, m-of-n)
  └── Mnemonic (name, pubkey only)          # per party
        └── ChildKey (index → u feed)       # local secret, encrypted
              └── Account (index → pubkey Y) # Y public/replicated; share local
```

**One Postgres** container hosts DBs `node0,node1,node2` (MVP). Split later by
connection string.

---

## 5. Repository layout

Single binary in its own Go module that `replace`s the local fork.

```
tss-lib/                              # existing fork (module github.com/bnb-chain/tss-lib/v2)
└── walletapp/                        # NEW — module github.com/mahdiidarabi/tss-wallet
    ├── go.mod                        # replace github.com/bnb-chain/tss-lib/v2 => ../
    ├── cmd/node/main.go              # THE binary; runs 3x with different env
    ├── internal/
    │   ├── config/                   # env: SELF_INDEX, PEERS, COORDINATOR_ENABLED, keys
    │   ├── peers/                    # peer registry parse + health + client
    │   ├── db/
    │   ├── models/                   # registry (public) + secret models
    │   ├── crypto/
    │   │   ├── mnemonic.go           # BIP39 seed, master pubkey
    │   │   ├── derive.go             # BIP32 (secp256k1) + SLIP-0010 (ed25519)
    │   │   ├── deriveu.go            # child key -> deterministic u (251-bit)
    │   │   ├── recover.go            # Σ u_i -> private key + verify pubkey
    │   │   └── secretbox.go          # AES-256-GCM at rest
    │   ├── tssruntime/
    │   │   ├── party.go              # LocalParty lifecycle (ecdsa & eddsa)
    │   │   ├── keygen.go / signing.go
    │   │   ├── transport.go          # Transport iface (HTTP now, mTLS later)
    │   │   └── router.go             # tss.Message <-> /tss/message relay
    │   ├── coordinator/              # coordinator ROLE (mounted if enabled)
    │   │   ├── api.go                # /api/* control endpoints
    │   │   ├── orchestrator.go       # drive keygen/sign across peers
    │   │   └── admin.go              # GoAdmin wiring + action pages
    │   └── partysvc/                 # party ROLE (always mounted)
    │       ├── api.go                # /wallets, /mnemonics, /children, /accounts, /tss/message
    │       └── service.go
    ├── deploy/
    │   ├── docker-compose.yml
    │   ├── Dockerfile
    │   ├── initdb/                   # create node0/node1/node2 DBs
    │   └── .env.example
    └── README.md
```

The binary always starts the **party** HTTP server (`:9000`). If
`COORDINATOR_ENABLED=true` it *also* starts the **coordinator** server
(`:8080`, admin + `/api`). You can enable the coordinator on all nodes or one.

Libs: `github.com/tyler-smith/go-bip39`, `go-bip32` (secp256k1), a SLIP-0010
helper (ed25519); secp256k1 ops via tss-lib `crypto` + btcec.

---

## 6. Data models (per node)

Each node's DB has **registry (public)** tables + **secret** tables. When a node
coordinates, it reads/writes registry tables; keygen/sign only need the peer
registry + local secrets, so any node can coordinate those.

### 6.1 Registry (public — replicated best-effort across nodes)

```
peers                                  -- mirror of the PEERS config (for admin/display)
  party_index  int pk
  base_url     text
  moniker      text

wallets
  id            uuid pk
  name          text unique            -- "wallet-1"
  scheme        text                   -- "ecdsa" | "eddsa"
  min_signers   int                    -- m
  total_parties int                    -- n
  created_at    timestamptz

mnemonic_pubkeys                       -- public keys collected from parties
  id           uuid pk
  wallet_id    uuid fk
  name         text                    -- "mnemonic-1"
  party_index  int
  pubkey_hex   text
  unique(wallet_id, name, party_index)

accounts
  id           uuid pk
  wallet_id    uuid fk
  mnemonic_name text
  child_index  int
  scheme       text
  pubkey_hex   text                    -- group key Y (agreed by all parties)
  status       text                    -- "pending"|"ready"|"failed"
  created_at   timestamptz
  unique(wallet_id, mnemonic_name, child_index)

jobs                                   -- audit (never store words)
  id uuid pk; type text; wallet_id uuid; account_id uuid; status text;
  request jsonb; result jsonb; error text; created_at timestamptz; finished_at timestamptz
```

### 6.2 Secret (local to this node, encrypted at rest)

```
my_mnemonics                           -- WORDS NOT STORED
  id            uuid pk
  wallet_name   text
  name          text                   -- "mnemonic-1"
  scheme        text
  master_pubkey text                   -- integrity anchor
  unique(wallet_name, name)

child_keys                             -- the "feed"
  id            uuid pk
  my_mnemonic_id uuid fk
  child_index   int
  child_pubkey  text
  enc_u         bytea                  -- AES-256-GCM( big-endian u_i )
  unique(my_mnemonic_id, child_index)

key_shares
  id            uuid pk
  wallet_name   text
  mnemonic_name text
  child_index   int
  scheme        text
  party_index   int
  pubkey_hex    text                   -- account Y (cross-check)
  enc_savedata  bytea                  -- AES-256-GCM( json(LocalPartySaveData) )
  unique(wallet_name, mnemonic_name, child_index)

preparams                              -- cached Paillier safe primes (ECDSA)
  id uuid pk; enc_preparams bytea; created_at timestamptz

sessions                               -- two-phase coordination state (§11)
  id            uuid pk                 -- session_id (from coordinator)
  type          text                   -- "keygen" | "sign"
  wallet_name   text
  mnemonic_name text
  child_index   int
  scheme        text
  digest_hex    text                   -- sign only; the message to sign
  peers         jsonb                   -- participants for this session
  self_index    int
  status        text                   -- see §11.0 state machine
  pubkey_hex    text                   -- keygen result
  sig_r         text                   -- sign result
  sig_s         text                   -- sign result
  error         text
  created_at    timestamptz
  updated_at    timestamptz
```

**Encryption at rest** (`secretbox.go`): AES-256-GCM, key from env
`PARTY_ENC_KEY` (32 bytes base64). We store the derived `u` (not raw child priv)
so keygen never re-needs words.

---

## 7. Where words flow (security note)

**Words never leave the party that owns them, and never pass through the
coordinator.** This is a hard rule.

Setup is split into a **fan-out phase** (no words) and a **local phase**
(words, per party):

1. **Fan-out (coordinator → all parties), no words.** The coordinator creates
   the *wallet* and the *mnemonic model* (`{name, scheme}` only) on every
   party. A "mnemonic model" is an empty slot: it has a name and a scheme but
   **no words and no public key yet**.
2. **Local (each party, on its own admin panel), words.** The operator of each
   party pastes **that party's own** words into **that party's own** admin
   panel. Two local actions consume words, then discard them (never persisted):
   - **Register words:** validate the mnemonic, compute its master public key,
     and store *only that public key* into the party's own mnemonic-model row.
     Fully independent — needs no coordinator and no other party.
   - **Generate children/feed:** re-supply the same words, derive `u_i` for a
     range of child indices, store them **encrypted**.

Because each party has a **different** mnemonic and enters it on its **own**
node, no node but the owner ever sees, relays, or stores another party's words.
The coordinator-relayed delivery that earlier drafts allowed is **removed**.

All other operations (keygen, signing) need **no words**.

---

## 8. Deterministic-U derivation spec

`SetDeterministicU` requires `bitLen(u) ∈ [250,252]` (`params.go:67`) → target
**exactly 251 bits**, deterministically.

```
deriveU(mnemonic, childIndex, scheme) -> *big.Int:
  1. seed  = bip39.NewSeed(mnemonic, "")
  2. child key at path:  ecdsa: m/44'/60'/0'/0/childIndex (BIP32 secp256k1)
                         eddsa: m/44'/501'/childIndex'    (SLIP-0010 ed25519)
     take 32-byte child private scalar k.
  3. h = SHA-256("tss-u|" || scheme || "|" || k)
  4. u = big.Int(h[:32])
  5. u.SetBit(u,250,1); for i in 251..255: u.SetBit(u,i,0)   // -> bitLen == 251
  6. return u
```
Bit-for-bit stable forever; golden-tested. `enc_u` stores exactly this `u`.

---

## 9. API contracts

All node-to-node calls carry `Authorization: Bearer <INTERNAL_TOKEN>` (401
otherwise). JSON.

### 9.1 Party role — served by every node (`:9000`)

```
POST /wallets                          // coordinator provisions a wallet config (fan-out target)
  req: { name, scheme, min_signers, total_parties, self_index, peers:[{index,base_url}] }

POST /wallets/:wallet/mnemonics        // create an EMPTY mnemonic model (fan-out target, NO words)
  req: { name, scheme }  -> res: { name, scheme, registered:false }
  note: creates the slot only; master_pubkey stays empty until words are
        registered locally (below). Idempotent.

POST /wallets/:wallet/mnemonics/:mnemonic/register     // register words — LOCAL, never relayed
  req: { mnemonic }  -> res: { master_pubkey }
  note: validates the mnemonic, computes+stores ONLY its public key into this
        party's own model row. Not called by the coordinator. Words discarded
        after use. Re-registering different words for the same model -> 409.

POST /wallets/:wallet/mnemonics/:mnemonic/children     // generate feed — LOCAL, never relayed
  req: { mnemonic, from_index, count } -> res: { children:[{index,pubkey}] }
  note: requires the model to be registered first (words must match the stored
        pubkey). Not called by the coordinator.

# ---- Keygen: PHASE 1 (prepare) ----  see §11.1
POST /sessions/keygen/prepare
  req: { session_id, wallet, mnemonic, child_index, scheme, peers:[all n], self_index }
  res: { session_id, status:"ready"|"not_ready", reason }
  note: validate feed enc_u[child_index] exists AND no ready account already;
        create session (status="ready"); DO NOT start TSS yet.

# ---- Sign: PHASE 1 (propose) ----  see §11.2
POST /sessions/sign/prepare
  req: { session_id, wallet, mnemonic, child_index, scheme, digest_hex, signers:[m], self_index }
  res: { session_id, status:"accepted"|"rejected", reason }
  note: validate key_share exists; store the message; MVP AUTO-ACCEPT
        (status="accepted"). Human/policy approval can gate this later.

# ---- Shared session control: PHASE 2 (confirm) / 3 (commit) / 4 (result) ----
GET  /sessions/:id                     // PHASE 2: coordinator re-checks status
  res: { status, type, pubkey_hex?, sig_r?, sig_s?, error? }
POST /sessions/:id/commit              // PHASE 3: start the TSS ceremony (async)
  res: 202                             // status -> "running"; keygen/sign runs, pumps /tss/message
  note keygen: load enc_u; SetDeterministicU(u); run keygen; store share; status->"completed"+Y
  note sign : load key_share; run signing; status->"completed"+(r,s)
POST /sessions/:id/abort               // cancel a prepared/running session
  res: 200                             // status -> "aborted"
GET  /sessions/:id/result              // PHASE 4: fetch outcome
  res: { status:"completed", pubkey_hex } | { status:"completed", r, s }
     | { status:"running" } | { status:"failed"|"rejected"|"aborted", error }

POST /tss/message
  req: { session_id, from_index, to_index|null, is_broadcast, wire_b64 }
  note: tss.ParseWireMessage(wire, fromID, isBroadcast) -> party.Update(msg).

POST /internal/report                  // party -> coordinator: keygen/sign result
GET  /health
```

### 9.2 Admin server — served by EVERY node (`:8080`)

The `:8080` admin server runs on **every** node (see §10). Its routes fall into
two groups. **Orchestration** routes fan out to peers and exist only when
`COORDINATOR_ENABLED=true`. **Local** routes act only on this node's own DB and
secrets and exist on every node. Both groups sit behind the admin basic-auth.

```
# ---- Orchestration (coordinator-enabled nodes only) — fan out, NO words ----
POST /api/wallets                      { name, scheme, min_signers, total_parties }
                                       -> fan-out POST /wallets to all peers
POST /api/wallets/:w/mnemonics         { name }   // scheme taken from the wallet
                                       -> fan-out POST /wallets/:w/mnemonics (empty model) to all peers
# /api/accounts, /api/accounts/:id/sign, /api/recover -> later milestones (§11, §12)

# ---- Local (every node) — words stay here, called in-process ----
POST /admin/wallets/:w/mnemonics/:m/register   { mnemonic }   // this node's own words
POST /admin/wallets/:w/mnemonics/:m/children   { from_index, count, mnemonic }
GET  /admin/...                        // web UI (§10)
```

**No word relay exists.** The coordinator only ever sends `{name, scheme}` for a
mnemonic model; it never sends, receives, or stores words. Each party's public
key stays on that party; the coordinator has no cross-party pubkey view in the
MVP (a read-only "who has registered" overview that GETs public keys — never
words — is a possible later addition).

---

## 10. Admin panel

Mounted at `/admin` on **every** node (basic-auth, `ADMIN_USER`/`ADMIN_PASS`).
The panel a given node shows depends on its role:

- **Local actions (every node).** The operator of *this* node manages *this*
  node's own secrets: **register my words** (one box — this party's own
  mnemonic; populates this node's master public key) and **generate my
  children** (this party's feed). These are the only two word-handling screens,
  and they only ever touch the local DB.
- **Orchestration actions (coordinator-enabled nodes only).** **Wallets**
  (create → fan out `m-of-n`) and **Mnemonic models** (create an empty
  `{name, scheme}` slot → fan out). No words here — the coordinator never sees
  them.

So the "master" node's panel shows both groups; a party-only node's panel shows
just the local group. Every node still lists the wallets and mnemonic models it
holds (delivered by fan-out) so its operator knows what to register against.

> Note: the plan originally named **GoAdmin** as the framework. The MVP uses a
> minimal built-in `html/template` UI instead — GoAdmin's auto-CRUD doesn't fit
> these action pages (words are transient inputs, never table columns) and it's
> a heavy dependency. The route/behavior contract above is what matters;
> swapping in GoAdmin later is possible without changing it.

Later action pages (once the TSS runtime exists): **Accounts** (create →
keygen), **Sign**, **Recover**, **Jobs** (audit).

---

## 11. TSS orchestration (two-phase)

Both keygen and signing use a **two-phase handshake** so the coordinator never
starts an expensive/irreversible ceremony until **every** required party has
acknowledged it is ready. This is the "ask first, then re-check, then order, then
collect result" flow you described.

Low-level TSS message pattern (unchanged): `LocalParty` emits `tss.Message` on
`out` → `WireBytes()` → base64 → POST peer `/tss/message` → receiver
`tss.ParseWireMessage` → `party.Update`; `end` = done. Peers resolved through the
**peer registry**.

### 11.0 Session state machine (per party)

```
Keygen:  (prepare) ──► ready ──(confirm ok)──► [commit] ──► running ──► completed(Y)
                         │                                      │
                    (feed missing)                          (error)
                         ▼                                      ▼
                     not_ready ──(coordinator aborts)──► aborted   failed

Sign:    (propose) ──► accepted ──(confirm ok)──► [commit] ──► running ──► completed(r,s)
                         │  ▲                                     │
                  (no share/policy)                           (error)
                         ▼                                      ▼
                     rejected ──(coordinator aborts)──► aborted   failed
```
Phase mapping to endpoints (§9.1): **1 prepare** = `/sessions/keygen|sign/prepare`
· **2 confirm** = `GET /sessions/:id` · **3 commit** = `POST /sessions/:id/commit`
· **4 result** = `GET /sessions/:id/result`. Abort at any time via
`POST /sessions/:id/abort`.

### 11.1 Account creation (keygen) — all `n` parties

```
Coordinator.CreateAccount(wallet, mnemonic, index):
  t=min_signers-1; peers=registry(all n); session=uuid()

  # PHASE 1 — PREPARE: ask each party if it's ready
  for P in peers:
     r = POST P/sessions/keygen/prepare {session, wallet, mnemonic, index, scheme, peers, P.index}
  # PHASE 2 — CONFIRM: re-check all are still "ready"
  for P in peers: require GET(P/sessions/session).status == "ready"
  if any not "ready":
     for P: POST P/sessions/session/abort ; account.status="failed"; return

  # PHASE 3 — COMMIT: order the ceremony
  for P in peers: POST P/sessions/session/commit
     # party: u=decrypt(enc_u[index]); params=NewParameters(curve,ctx,selfID,n,t)
     #        SetDeterministicU(u); keygen.NewLocalParty(...).Start();
     #        pump out<->/tss/message; on end(save): store share; status=completed(Y)

  # PHASE 4 — RESULT: collect each party's group pubkey
  for P in peers: poll GET P/sessions/session/result until completed -> Y_P
  if all Y_P equal: store account Y, status="ready"  else "failed"
```
> ECDSA keygen needs `LocalPreParams` (expensive) — generate once per node at
> first boot, cache in `preparams`, reuse. EdDSA needs none.

### 11.2 Signing — any `m` parties

```
Coordinator.Sign(account, digest):
  signers = m healthy peers; t=min_signers-1; session=uuid()

  # PHASE 1 — PROPOSE: send the message; each party pending->accepted/rejected (MVP auto-accept)
  for P in signers:
     r = POST P/sessions/sign/prepare {session, wallet, mnemonic, index, scheme, digest_hex, signers, P.index}
  # PHASE 2 — CONFIRM: ask again whether accepted
  for P in signers: require GET(P/sessions/session).status == "accepted"
  if any "rejected":
     for P: POST P/sessions/session/abort ; return rejected

  # PHASE 3 — COMMIT: order the signing
  for P in signers: POST P/sessions/session/commit
     # party: share=decrypt(key_share); params=NewParameters(curve,ctx,selfID,m,t)
     #        signing.NewLocalParty(big.Int(digest), params, share, out, end).Start()
     #        pump; on end(sig): status=completed(r,s)

  # PHASE 4 — RESULT: collect the signature (from any signer; all agree)
  poll GET signer/sessions/session/result until completed -> (r,s)
  return (r,s) | 64-byte sig
```
Refs: `ecdsa/signing/local_party.go:103`; `common.SignatureData{R,S}`
(`common/signature.pb.go:40`). Verify vs `Y` with stdlib in tests.

> **Idempotency & timeouts:** `session_id` makes prepare/commit idempotent (a
> retried prepare returns the same session). The coordinator sets a per-phase
> timeout; on timeout or any party failure it broadcasts `abort` so no party is
> left with a half-open session. A background sweeper marks stale `running`
> sessions `failed`.

---

## 12. Recovery module

Reconstruct `x` for `(wallet, mnemonic, child_index)`:
1. **Operator-supplied (default):** paste all `n` parties' words →
   `x = Σ deriveU(words_i, index, scheme) mod N`; verify pubkey == stored `Y`.
2. **Party-assisted (break-glass, off by default):** each party returns its `u_i`
   via `/internal/reveal-u`; coordinator sums.

Needs **all `n` mnemonics + child index + scheme** for `x`; the `m-of-n` is
needed to reproduce/verify the shares.

---

## 13. Docker & deployment

`deploy/docker-compose.yml` (single VPS): `postgres` (creates
`node0/node1/node2` via `initdb/`) + three `node` services from the **same
image**, differing only by env:
```
SELF_INDEX, DB_DSN, PARTY_ENC_KEY, INTERNAL_TOKEN,
PEERS=0@http://node0:9000,1@http://node1:9000,2@http://node2:9000,
COORDINATOR_ENABLED (true on the master node(s) only; gates orchestration),
ADMIN_USER/PASS (required on EVERY node — every node runs an admin panel),
LISTEN_PARTY=:9000, LISTEN_COORD=:8080 (admin server, runs on every node)
```
Production VPS: coordinator behind a TLS reverse proxy; party ports internal.
Keep `PARTY_ENC_KEY` out of images (host/Docker secret); rotate `INTERNAL_TOKEN`.
**Back up each node DB + each mnemonic (external) independently** — losing a
node's data is recoverable only from that node's mnemonic, which is not stored.

**Transport abstraction:** `tssruntime/transport.go`
`type Transport interface { Send(peer, msg) error }`; v1 HTTP+bearer via peer
registry. Multi-VPS later: public URLs + mTLS `http.Client`, registry-only change.

---

## 14. Phased milestones

1. **Scaffold** — `walletapp/` module, config incl. `PEERS` parsing + peer
   registry + `/health`, GORM/migrations, compose booting 3 nodes + postgres.
2. **Crypto core** — mnemonic/derive/deriveu/recover/secretbox; golden tests
   (fixed mnemonic → fixed `u`, child pubkey, `Σ u_i` → known key). *Highest risk.*
3. **Party role: wallets + mnemonics + feed** — fan-out wallet + empty
   mnemonic-model creation; **local** word registration (pubkey-only) and feed
   generation on each party's own admin panel; words never persisted or relayed;
   integrity check.
4. **TSS runtime + transport** — party wrapper, peer-registry routing,
   `/tss/message`; prove local `n`-party ECDSA keygen with deterministic `u`.
5. **Sessions + coordinator (keygen)** — `sessions` table + state machine
   (§11.0), the `prepare/confirm/commit/result` party endpoints, and the
   coordinator's two-phase keygen orchestrator over the registry;
   pubkey-agreement, encrypted share persistence, abort/timeout handling; verify
   **any** node can coordinate.
6. **Signing** — two-phase sign session (propose→accept→commit→result, MVP
   auto-accept); verify `(r,s)` vs `Y`.
7. **EdDSA** — ed25519 path (SLIP-0010, `eddsa/`); verify `ed25519.Verify`.
8. **Recovery** — `/api/recover` + pubkey match.
9. **GoAdmin panel** — tables + action pages, per-wallet threshold, peer view.
10. **Hardening & deploy** — TLS, secrets, backups, runbook; recover a key into
    an external wallet to prove end-to-end recoverability.

---

## 15. Open items to confirm

Defaults in **bold**.

1. **Coordinator enablement:** RESOLVED — the admin panel now runs on **every**
   node regardless of coordinator role (§10). `COORDINATOR_ENABLED` only gates
   the orchestration (fan-out) actions, not whether an admin panel exists. The
   demo `docker-compose` designates node0 as the coordinator/master and
   node1/node2 as party-only.
2. **Registry consistency:** MVP = the coordinating node is the write source for
   registry rows; peers store what they receive. Fine for MVP, or need active
   cross-node sync of public metadata now?
3. **Words delivery** (§7): RESOLVED — **direct-to-party only**. Words are never
   relayed through the coordinator; each party registers its own words on its
   own admin panel. (This is the whole point of splitting mnemonic-model
   creation, which fans out, from word registration, which is local.)
4. **Feed storage:** store derived **`u`** (keygen input) vs. also raw child priv.
5. **Signer selection:** **lowest `m` healthy indices**; failover policy?
6. **EdDSA path** default `m/44'/501'/i'`; confirm if a chain path is required.
7. **Recovery exposure:** **in-panel super-admin** vs. air-gapped only.
8. **One Postgres, 3 DBs** (MVP) vs. one per node now.
9. **Multiple mnemonics per wallet:** modeled, **capped at 1 for MVP**.
10. **Sign approval:** MVP = **parties auto-accept** at the propose phase. Later:
    require human/policy approval before a party moves `pending → accepted`
    (per-party allowlists, spend limits, dual-control). Confirm this is a v2 item.
11. **Coordinator wait model:** the operator's `POST /api/accounts` and
    `/sign` — **block until phases complete** (simple, synchronous) or return a
    job id and poll? Default: **block** for MVP with a server-side timeout.

---

*Start with Phases 1–2; the crypto core (§8) must be provably deterministic.*
