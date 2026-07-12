package admin

import "html/template"

// Minimal, dependency-free HTML templates for the admin UI (see
// IMPLEMENTATION_PLAN.md §10). Each page is fully self-contained rather than
// composed from a shared layout — with only a handful of pages, that's
// simpler than solving html/template's global-template-name collisions.
//
// A quick primer on the {{ }} syntax used below, for anyone who hasn't
// used Go's html/template package before:
//   - {{.Foo}} prints the "Foo" field of whatever data value was passed to
//     Execute(...) (see admin.go, e.g. gin.H{"Wallets": wallets}).
//   - {{range .Foo}} ... {{end}} loops over a slice, running the ... part
//     once per element; inside the loop, {{.}} means "the current
//     element" and {{.Bar}} means "the current element's Bar field."
//   - {{if .Foo}} ... {{else}} ... {{end}} is a normal if/else.
//   - {{$.Foo}} means "Foo on the original top-level data, not on
//     whatever .range switched . to" — used inside a {{range}} block when
//     we still need something from outside the loop.
//   - Everything printed this way is automatically HTML-escaped (that's
//     the whole point of html/template over plain text/template): if a
//     wallet name or error message contains "<script>", it comes out on
//     the page as literal text, not as a tag the browser would run.
//   - template.Must(...) means "parse this template, and if there's a
//     syntax error in it, panic immediately at program startup" — a broken
//     template is a bug in this file, not a runtime possibility.
const style = `
<style>
  body { font-family: -apple-system, sans-serif; max-width: 900px; margin: 2rem auto; padding: 0 1rem; color: #1a1a1a; }
  nav a { margin-right: 1rem; }
  table { border-collapse: collapse; width: 100%; margin: 1rem 0; }
  th, td { border: 1px solid #ccc; padding: 0.4rem 0.6rem; text-align: left; font-size: 0.9rem; }
  th { background: #f4f4f4; }
  form { margin: 1rem 0; padding: 1rem; border: 1px solid #ddd; border-radius: 6px; }
  label { display: block; margin-top: 0.6rem; font-weight: 600; }
  input, select, textarea { width: 100%; padding: 0.3rem; margin-top: 0.2rem; box-sizing: border-box; }
  textarea { font-family: monospace; height: 3.5rem; }
  button { margin-top: 1rem; padding: 0.5rem 1.2rem; cursor: pointer; }
  .ok { color: #0a7d2c; }
  .err { color: #b30000; }
  .muted { color: #666; font-size: 0.85rem; }
  code { background: #f4f4f4; padding: 0.1rem 0.3rem; word-break: break-all; }
</style>
<nav><a href="/admin/wallets">Wallets</a></nav>
`

// walletsTmpl lists the wallets this node holds. The "new wallet" form is a
// fan-out (orchestration) action, so it's only shown when this node is the
// coordinator ({{if .IsCoordinator}}).
var walletsTmpl = template.Must(template.New("wallets").Parse(style + `
<h1>Wallets</h1>
{{if .Wallets}}
<table>
  <tr><th>Name</th><th>Scheme</th><th>m-of-n</th><th></th></tr>
  {{range .Wallets}}
  <tr>
    <td>{{.Name}}</td>
    <td>{{.Scheme}}</td>
    <td>{{.MinSigners}}-of-{{.TotalParties}}</td>
    <td><a href="/admin/wallets/{{.Name}}">manage</a></td>
  </tr>
  {{end}}
</table>
{{else}}
<p class="muted">No wallets on this node yet.</p>
{{end}}

{{if .IsCoordinator}}
<form method="post" action="/admin/wallets">
  <h3>New wallet (fans out to all parties)</h3>
  <label>Name</label>
  <input type="text" name="name" required>
  <label>Scheme</label>
  <select name="scheme">
    <option value="ecdsa">ecdsa (secp256k1)</option>
    <option value="eddsa">eddsa (ed25519)</option>
  </select>
  <label>Min signers (m)</label>
  <input type="number" name="min_signers" min="1" value="2" required>
  <label>Total parties (n)</label>
  <input type="number" name="total_parties" min="1" value="{{.DefaultTotalParties}}" required>
  <button type="submit">Create</button>
</form>
{{else}}
<p class="muted">This node is a party (not the coordinator), so it can't create
wallets. Wallets appear here once the coordinator creates and fans them out.</p>
{{end}}
`))

// walletDetailTmpl shows one wallet and THIS node's own mnemonic models for
// it. For each model it shows whether this node has registered its words yet,
// and links to the matching local action (register words, or — once
// registered — generate children). The "create mnemonic model" form is a
// fan-out action, shown only on the coordinator.
var walletDetailTmpl = template.Must(template.New("wallet_detail").Parse(style + `
<h1>Wallet: {{.Wallet.Name}}</h1>
<p class="muted">{{.Wallet.Scheme}}, {{.Wallet.MinSigners}}-of-{{.Wallet.TotalParties}} &middot; you are party {{.SelfIndex}}</p>

<h3>Mnemonic models (this node's own words)</h3>
{{if .Models}}
<table>
  <tr><th>Name</th><th>This node's status</th><th>Master pubkey (this node)</th><th></th></tr>
  {{range .Models}}
  <tr>
    <td>{{.Name}}</td>
    {{if .IsRegistered}}
      <td><span class="ok">registered</span></td>
      <td><code>{{.MasterPubkey}}</code></td>
      <td><a href="/admin/wallets/{{$.Wallet.Name}}/mnemonics/{{.Name}}/children">generate children</a></td>
    {{else}}
      <td><span class="muted">not registered</span></td>
      <td class="muted">—</td>
      <td><a href="/admin/wallets/{{$.Wallet.Name}}/mnemonics/{{.Name}}/register">register words</a></td>
    {{end}}
  </tr>
  {{end}}
</table>
{{else}}
<p class="muted">No mnemonic models yet. The coordinator creates them and fans
them out to every party; then each party registers its own words here.</p>
{{end}}

{{if .IsCoordinator}}
<form method="post" action="/admin/wallets/{{.Wallet.Name}}/mnemonics">
  <h3>New mnemonic model (fans out an empty {name, scheme} to all parties)</h3>
  <p class="muted">No words here — this only creates the slot. Each party then
  registers its own words on its own admin panel.</p>
  <label>Mnemonic name</label>
  <input type="text" name="name" value="mnemonic-1" required>
  <button type="submit">Create model</button>
</form>
{{end}}
`))

// registerWordsFormTmpl is the LOCAL "register my words" form: a single box
// for THIS node's own mnemonic.
var registerWordsFormTmpl = template.Must(template.New("register_words").Parse(style + `
<h1>Register words: {{.WalletName}} / {{.MnemonicName}}</h1>
<p class="muted">These are <strong>this node's own</strong> words (you are party
{{.SelfIndex}}). They are used to compute and store this node's public key, then
discarded — never saved, never sent to any other node.</p>
<form method="post" action="/admin/wallets/{{.WalletName}}/mnemonics/{{.MnemonicName}}/register">
  <label>Mnemonic (12 or 24 word BIP39 phrase)</label>
  <textarea name="mnemonic" placeholder="word word word ..." required></textarea>
  <button type="submit">Register</button>
</form>
<p><a href="/admin/wallets/{{.WalletName}}">back</a></p>
`))

// childrenFormTmpl is the LOCAL "generate my children" form: a single box for
// THIS node's own mnemonic, plus the index range.
var childrenFormTmpl = template.Must(template.New("children_form").Parse(style + `
<h1>Generate children: {{.WalletName}} / {{.MnemonicName}}</h1>
<p class="muted">Re-enter <strong>this node's own</strong> words (you are party
{{.SelfIndex}}). Words are never stored, so they're needed again each time.</p>
<form method="post" action="/admin/wallets/{{.WalletName}}/mnemonics/{{.MnemonicName}}/children">
  <label>From index</label>
  <input type="number" name="from_index" min="0" value="0" required>
  <label>Count</label>
  <input type="number" name="count" min="1" value="5" required>
  <label>Mnemonic (12 or 24 word BIP39 phrase)</label>
  <textarea name="mnemonic" placeholder="word word word ..." required></textarea>
  <button type="submit">Generate</button>
</form>
<p><a href="/admin/wallets/{{.WalletName}}">back</a></p>
`))

// resultTmpl shows a single success message or a single error — used for the
// local actions and for simple validation failures.
var resultTmpl = template.Must(template.New("result").Parse(style + `
<h1>{{.Title}}</h1>
{{if .Error}}
<p class="err">{{.Error}}</p>
{{else}}
<p class="ok">{{.OK}}</p>
{{end}}
<p><a href="{{.BackHref}}">back</a></p>
`))

// fanoutResultTmpl shows a per-party outcome table — used after an
// orchestration action that fanned out to every node.
var fanoutResultTmpl = template.Must(template.New("fanout_result").Parse(style + `
<h1>{{.Title}}</h1>
<table>
  <tr><th>Party</th><th>Status</th><th>Detail</th></tr>
  {{range .Rows}}
  <tr>
    <td>{{.PartyIndex}}</td>
    <td>{{if .Ok}}<span class="ok">ok</span>{{else}}<span class="err">failed</span>{{end}}</td>
    <td>{{.Detail}}</td>
  </tr>
  {{end}}
</table>
<p><a href="{{.BackHref}}">back</a></p>
`))

// childrenResultTmpl shows the child keys this node just derived, or an error.
var childrenResultTmpl = template.Must(template.New("children_result").Parse(style + `
<h1>{{.Title}}</h1>
{{if .Error}}
<p class="err">{{.Error}}</p>
{{else}}
<table>
  <tr><th>Index</th><th>Pubkey</th></tr>
  {{range .Children}}
  <tr><td>{{.Index}}</td><td><code>{{.Pubkey}}</code></td></tr>
  {{end}}
</table>
{{end}}
<p><a href="{{.BackHref}}">back</a></p>
`))
