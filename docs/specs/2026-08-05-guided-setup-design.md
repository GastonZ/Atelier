# Guided Setup — Design

**Date:** 2026-08-05
**Status:** Proposed
**Scope:** Dragon Atelier — one-button environment setup, optional extras catalog, and updates

---

## 1. Problem

Dragon Atelier is only useful to someone who already has the whole AI-agent stack
installed and configured. That is a small audience: today, one person.

The goal is to make Atelier usable by people who have never programmed — a shop
owner running an e-commerce business, a partner organising their work — by giving
them a single, obvious action on first launch that leaves them with a working,
authenticated agent CLI and a project of their own.

The same machinery must keep serving the developer audience, which needs a
strictly larger set of tools.

## 2. Goals

1. A first-run action on the welcome screen that installs everything needed and
   ends with the CLI **authenticated and verified**, not merely present on disk.
2. Two install profiles — **Creator** and **Developer** — so a non-technical user
   is never asked to install a Go toolchain.
3. An **extras catalog**: optional skills and agents, curated and published by the
   maintainer, that any user can browse and add from inside the TUI.
4. An **update** action that refreshes the catalog and installed components,
   so users never run a command to get new content.
5. Never damage an existing, working configuration — the maintainer runs this same
   binary as a daily driver against a live `~/.claude`.
6. A **copy-paste bootstrap prompt**, published in the README, that gets a person
   from "I have nothing but a chat window" to a running Atelier.

## 3. Non-goals

- Cross-platform installation. Windows only for the first release. The engine is
  designed so macOS (Homebrew) and Linux slot in as another provider, but no
  non-Windows installation code ships now.
- The project website. It is planned, it is generated from the same source as the
  bootstrap prompt (§5.3), and it is deliberately deferred past phase 1.
- Managing accounts or billing. Atelier verifies authentication; it never creates
  accounts or handles payment.
- Authoring the Creator skill content. That is real work, but it is content, not
  code, and it is tracked separately (§11).
- Uninstalling third-party tools. Atelier can remove what it installed into its
  own directories; it never uninstalls Node.js, Go, or git.

## 4. Core insight: one source of truth

Install, add, and update are not three features. They are one engine reading one
source of truth, entered from three places in the UI. The user-facing
documentation — the bootstrap prompt and, later, the website — is generated from
that same source rather than written by hand.

```
                    manifest.yaml  (pinned release asset)
                            │
              ┌─────────────┴─────────────┐
              ▼                           ▼
    ┌───────────────────┐        ┌──────────────────┐
    │   setup engine    │        │  generated docs  │
    │ detect → plan →   │        │  bootstrap prompt│
    │ apply → verify    │        │  website (later) │
    └───────────────────┘        └──────────────────┘
      ▲       ▲       ▲
      │       │       │
   Setup   Catalog  Update
(first run)(browse) (refresh)
```

Building the manifest and the engine first makes the catalog and update features
nearly free. Building the three flows independently guarantees they diverge.
Hand-writing the prompt guarantees it goes stale by the second release, silently.

## 5. The manifest

A single YAML document describing every installable thing. It ships as a release
asset of the Atelier repository itself, which reuses the existing tag-triggered
release workflow and means the manifest is **automatically pinned to a version**.
No second repository, no floating `master` reference.

```yaml
schema_version: 1

tools:
  - id: node
    label: Node.js
    detect: { command: node, args: ["--version"] }
    install: { winget: OpenJS.NodeJS.LTS }

  - id: claude-code
    label: Claude Code
    detect: { command: claude, args: ["--version"] }
    install: { npm: "@anthropic-ai/claude-code" }
    requires: [node]
    auth:
      login:  { command: claude, args: ["login"] }
      verify: { command: claude, args: ["auth", "status"] }
    launcher: { label: "Claude Code", command: claude }

  - id: go
    label: Go
    detect: { command: go, args: ["version"] }
    install: { winget: GoLang.Go }

skills:
  - id: ecommerce-listings
    label: Product listings and descriptions
    description: Writes and improves product copy for an online shop.
    category: business
    path: packs/skills/ecommerce-listings
    sha256: "<checksum>"

packs:
  - id: creator
    label: Work and personal organisation
    tools:  [node, claude-code]
    skills: [ecommerce-listings, daily-notes]

  - id: developer
    label: Programming and development
    tools:  [node, claude-code, git, go]
    skills: [systematic-debugging, tdd-workflow, verification-before-completion]
```

### 5.1 Install actions are typed, never free-form

This is the single most important security property of the design.

A manifest entry cannot contain a shell command. It declares `winget: <package-id>`
or `npm: <package-name>`, and the engine constructs the command itself from a fixed
template. A compromised manifest can therefore cause a *named package* to be
installed — bad, but bounded — and cannot execute arbitrary code.

Skill payloads are content-addressed: every skill declares a `sha256`, and the
engine refuses to install a file whose hash does not match.

Combined with fetching from a pinned release asset over HTTPS, this closes the
"my repository runs code on my mother's computer" risk.

### 5.2 Tools are generic, not Claude-specific

`tools[]` already carries a `launcher` block that maps onto the existing
`config.Launcher{Label, Command, Args}` type (`internal/config/atelier.go:21`).
Adding Codex or Gemini as installable options is a manifest edit, not a code
change. Installing a tool registers its launcher in `~/.atelier/config.yaml`.

Skills install into `~/.claude/skills/`, which is Claude Code specific. For other
CLIs the engine installs the tool and its launcher and skips the skill layer,
reporting that clearly rather than failing.

### 5.3 The bootstrap prompt

The setup button lives inside Atelier, but somebody has to install Atelier first.
A new user's machine may have nothing on it — except an AI chat window, which
every one of them already has open.

The bootstrap prompt is a block of text published in the README that the user
pastes into whatever assistant they use: a browser ChatGPT, Codex, Claude, Claude
Code. It then walks them through getting Atelier running.

**The prompt carries the exact steps; the assistant never invents them.** This is
the same rule as §5.1, applied to a different attack surface. A prompt that says
"help this person install Dragon Atelier" invites the model to hallucinate package
identifiers, stale download URLs, and wrong paths — to a user who has no way to
tell it is being lied to. The assistant's job is translation, pacing, and
troubleshooting over a script we control.

**Scope: minimum viable bootstrap.** The prompt does three things — download the
latest `dragon_atelier.exe` from the releases page, put it in a sensible folder,
and run it. Everything after that is the setup button: real code, with tests,
typed actions, and detection of what is already present. The least reliable
executor in the system gets the smallest and most verifiable job, and there is
exactly one implementation of the hard logic.

**Two execution modes, one text.** The prompt instructs the assistant to run the
steps itself when it has tool access, and to dictate them patiently when it does
not. The branch lives in the prompt, not in two maintained variants.

**Generation.** The prompt is rendered from the manifest — release version,
download URL, and target paths — and published as part of the release. The
website, when it happens, renders from the same data. Neither is hand-maintained.

## 6. Components

New package `internal/setup`, split by responsibility:

| File | Responsibility |
|---|---|
| `manifest.go` | Fetch, verify, parse, and cache the manifest. Falls back to the last good cached copy when offline. |
| `detect.go` | Answer "is this tool present, and at what version?" via `exec.LookPath` plus the declared `detect` probe. |
| `plan.go` | Given a pack and the detected state, produce an ordered `[]Step`. Pure function — the heart of the test suite. |
| `runner.go` | Execute a plan, emitting progress events. Knows nothing about the UI. |
| `providers.go` | Turn a typed install action into a command. `winget` and `npm` now; `brew`/`apt` later. |
| `state.go` | Read and write `~/.atelier/installed.json`. |

New TUI screens in `internal/tui`:

| File | Responsibility |
|---|---|
| `setup.go` | Pack choice → progress → auth → done. |
| `setup_wizard.go` | First-project wizard (§8.4). |
| `catalog.go` | Browse and toggle optional skills (phase 2). |

The runner communicates with the TUI the same way the existing agent monitor does:
it emits `tea.Msg` progress events, and the TUI is a pure renderer of them. No
setup logic lives in the view layer.

### 6.1 Install state

`~/.atelier/installed.json` records what **Atelier** installed:

```json
{
  "schema_version": 1,
  "manifest_version": "v0.5.0",
  "pack": "creator",
  "tools":  [{"id": "node", "version": "22.11.0", "installed_at": "..."}],
  "skills": [{"id": "ecommerce-listings", "sha256": "...", "installed_at": "..."}]
}
```

This file is what makes update, catalog state, and safe removal possible. Without
it, Atelier cannot distinguish what it owns from what the user already had — which
is exactly the distinction §7 depends on.

## 7. Not damaging an existing setup

The binary that runs this installer is the maintainer's daily driver, pointed at a
live `~/.claude`. The rules are absolute:

1. **Detect before acting.** A tool that is already present is never reinstalled.
   The step is reported as `already present — skipped`.
2. **Own only what you installed.** A skill directory that exists on disk but is
   absent from `installed.json` is treated as user-owned: skipped, never
   overwritten, and reported.
3. **Merge, never replace.** `settings.json` and `config.yaml` are read, modified
   in memory, and written atomically — reusing the existing atomic-write helper in
   `internal/config`. Whole-file replacement is not permitted anywhere.
4. **Back up first.** Any pre-existing file about to be modified is copied to
   `~/.atelier/backups/<timestamp>/` before the first write of a run.
5. **Dry run is the default in tests.** The runner takes a `commandRunner`
   interface; the entire suite executes against a fake. No test ever shells out.

## 8. Flows

### 8.1 Entry point

On launch, if `~/.atelier/installed.json` is absent, the welcome screen promotes a
primary call to action above the existing hints:

```
                         Dragon Atelier
                 Mission Control for AI Workflows

              ▸ Empezá acá — instalar todo   [Enter]

                  q: salir
```

Once setup has run, that line is replaced by a quieter `s: setup y herramientas`,
which is the door to the catalog and update actions.

### 8.2 Setup

1. **Pack choice** — one question, plain language: "¿Para qué vas a usar esto?"
   → *Trabajo y organización personal* (creator) or *Programar / desarrollo* (developer).
2. **Preflight** — resolve the manifest, detect what is present, and show the plan
   before anything is written. The user sees exactly what will happen and confirms.
3. **Apply** — execute steps in dependency order, streaming progress. Each step
   reports one of `installed`, `already present`, `skipped`, or `failed`.
4. **Auth** — run the tool's declared `login`, then poll `verify` until it reports
   success, with a visible timeout and an explicit "saltear por ahora" escape.
5. **Wizard** — §8.4.

### 8.3 Failure and resume

A failed step does not abort the run. The runner completes every step that does not
depend on the failure, then presents a summary with the failures, the actual command
output, and a `[r] reintentar lo que falló` action. Because the plan is derived from
detected state, re-running setup is naturally idempotent: everything that succeeded
is detected as present and skipped.

Fatal-only exceptions: no manifest available (and no cache), and no supported
install provider on the machine. In the second case Atelier degrades to a
detect-and-guide screen — it lists what is missing and opens the official download
page — rather than failing outright.

### 8.4 First project wizard

Two inputs, then Atelier calls the existing `registry.Add(name, path)`
(`internal/registry/registry.go:41`), creating the directory if it does not exist,
and jumps straight to that project's action menu.

```
¿En qué andás trabajando?
  > Mi tienda de ropa

¿Dónde lo guardamos?
  > C:\Users\Mama\Documentos\Mi tienda

  ✓ Tomo creado
```

The default path is `%USERPROFILE%\Documentos\<nombre>`. The user leaves setup
inside something that is theirs, not a demo.

### 8.5 Catalog (phase 2)

A list of every skill in the manifest not included in the installed pack, grouped
by category, with install state from `installed.json`. Space toggles, Enter applies.
Removal deletes only Atelier-owned directories.

This is what makes the maintainer's workflow work: find a useful accounting skill,
add it to the manifest, publish a release — and it appears in the user's catalog
after they press update.

### 8.6 Update (phase 2)

Re-fetch the manifest, diff against `installed.json`, and present what changed:
new catalog entries, skills whose checksum moved, tools with a newer version. The
user confirms and the same runner applies it.

### 8.7 Self-update (phase 3)

Windows cannot overwrite a running executable. The sequence is: download to
`dragon_atelier.exe.new`, rename the running binary to `.old`, rename `.new` into
place, relaunch, and delete `.old` on next start. Until phase 3, Atelier only
*detects* a newer release and tells the user where to get it.

## 9. Verification requirements at implementation time

These are commitments, not open questions. Each must be confirmed against the real
tool before any value is hardcoded, and each has a test asserting the recorded
behaviour:

- The exact winget package identifiers for Node.js, git, and Go.
- The exact login and auth-status invocations for each supported CLI. Claude Code's
  authentication entry point must be confirmed directly; it is not assumed.
- Whether `winget install` requires elevation for each package under a standard
  user account, and what its exit codes mean.
- Whether `npm install -g` succeeds without elevation on a default Windows
  Node.js installation.

Any of these that turns out to require elevation gets an explicit, plain-language
prompt in the UI rather than a silent UAC dialog appearing over the TUI.

## 10. Testing

The project's existing conventions apply: table-driven tests, injected seams, and
golden files for TUI output.

- `plan.go` is a pure function over (manifest, detected state, pack) and carries the
  densest tests: fresh machine, fully-installed machine, partial state, unknown
  tool, missing dependency, unsupported platform.
- `manifest.go`: valid parse, unknown schema version, checksum mismatch, malformed
  YAML, offline fallback to cache.
- `runner.go`: fake `commandRunner`; asserts ordering, skip-on-detected,
  continue-after-failure, and emitted event sequence.
- `state.go`: round-trip, corrupt file recovery, schema migration.
- Safety rules (§7) get explicit regression tests: pre-existing skill directory is
  not overwritten; `settings.json` with user keys survives a merge intact; a backup
  is written before the first modification.
- TUI screens get golden tests matching the existing `internal/tui` pattern.

## 11. Phasing

| Phase | Contents | Ships as |
|---|---|---|
| 1 | Manifest, engine, detect, setup flow, auth step, first-project wizard, generated bootstrap prompt | v0.5.0 |
| 2 | Catalog and update | v0.6.0 |
| 3 | Self-update | v0.7.0 |
| Later | Website, rendered from the manifest | — |

Phase 1 is the whole promise: a person with an empty machine ends up with a working,
authenticated agent and a project of their own. The bootstrap prompt belongs in
phase 1 because without it nobody outside this machine ever reaches the button.

Separately and in parallel — **the Creator pack needs content**. Every skill
currently installed is a development skill. Until skills exist for e-commerce
listings, bookkeeping, and personal organisation, the Creator pack installs a
working CLI attached to nothing useful. This is not blocked by any of the code
above and should start immediately.

## 12. Risks

| Risk | Mitigation |
|---|---|
| Damaging the maintainer's live `~/.claude` | §7, enforced by regression tests |
| Compromised manifest running arbitrary code | Typed actions only, checksums, pinned release asset (§5.1) |
| Authentication wall stops a non-technical user | Setup does not report success until `verify` passes (§8.2) |
| winget absent or restricted by policy | Degrade to detect-and-guide (§8.3) |
| Creator pack has no useful content | Tracked as parallel content work (§11) |
| Installing 400MB for someone who cannot use it | Preflight shows the plan before writing anything (§8.2) |
| Assistant hallucinates install steps in the bootstrap flow | Prompt carries verified steps; assistant never derives them (§5.3) |
| Bootstrap prompt drifts from reality across releases | Generated from the manifest at release time, never hand-edited (§5.3) |
| SmartScreen blocks an unsigned downloaded `.exe` | See §13 — unresolved, and the largest adoption risk in the design |

## 13. Unresolved: Windows SmartScreen

`dragon_atelier.exe` is unsigned. Windows Defender SmartScreen shows an
unrecognised downloaded executable a full-screen warning — *"Windows protected
your PC"* — whose default and most prominent button is **Don't run**. Proceeding
requires clicking *More info*, then *Run anyway*.

This lands on exactly the person this design exists for: someone non-technical,
at the very first step, with nobody beside them, being told by their operating
system that the thing they just downloaded is dangerous. A meaningful share of
them will stop there, and correctly so — that is the warning working as intended.

Nothing else in this design matters if users do not get past this screen.

### 13.1 What code signing actually buys — and what it does not

Verified against Microsoft's SmartScreen reputation documentation (last updated
2026-05-04):

- **No certificate removes the warning on first download.** A signed binary from a
  publisher without accumulated reputation still triggers the prompt.
- **EV certificates no longer bypass SmartScreen.** That behaviour was removed.
  Microsoft's own wording: *"Paying a premium for EV solely to avoid SmartScreen
  warnings is no longer justified."* For SmartScreen purposes an OV certificate is
  now equivalent to EV.
- **What signing does buy**, and it is not nothing:
  - The dialog shows a **verified publisher name** instead of "unknown publisher".
  - Reputation **accumulates across releases** under one signing identity. Unsigned
    binaries restart from zero reputation on **every single release**, forever.
  - Reputation builds organically with download volume — Microsoft states it can
    take several weeks and hundreds of clean installs. There is no submission
    process to accelerate it for consumer machines.
- **Windows 11 Smart App Control is stricter than SmartScreen.** Where enabled, it
  *blocks* unsigned executables outright rather than offering a "run anyway"
  escape, and it applies to all executables, not only downloaded ones.

The practical conclusion: signing is a long game that only pays off if it starts
early, because every unsigned release throws away reputation that a signed one
would have banked.

### 13.2 Options, with eligibility checked

| Option | Cost | Eligibility | First-run warning |
|---|---|---|---|
| Prepare the user in the bootstrap prompt | free | none | remains |
| **Certum Open Source Code Signing** | from ~€25/yr | individuals, must prove active open-source work | remains until reputation builds; publisher name shown |
| Azure Artifact Signing (ex-Trusted Signing) | ~$10/mo | **individuals: US and Canada only** | remains until reputation builds |
| Microsoft Store (MSIX) | free to publish | Store certification | **none — Microsoft re-signs** |

**Azure Artifact Signing is unavailable to this project.** Individual validation is
restricted to the United States and Canada, and Argentina is absent from the
organisation list as well. It is otherwise the best-fitting option — cheap, no
hardware token, native CI/CD integration — so it is worth re-checking if
availability expands.

**Certum Open Source is the viable paid path.** It is issued to physical persons
rather than companies, requires proof of active open-source development (this
repository qualifies), issues in 1–5 days, and offers a cloud-based key option.
The hardware-token variant cannot sign from GitHub Actions without a self-hosted
runner, so the cloud variant is the only one compatible with the existing release
workflow. **Certum's CI/CD support must be confirmed with them directly before
purchase** — their public page does not state it.

**The Microsoft Store is the only option that eliminates the warning outright.**
Store-distributed apps are re-signed by Microsoft and never show a SmartScreen
download warning. The cost is MSIX packaging and certification, which is real work
and constrains how the app is distributed and updated.

### 13.3 Decision — no paid signing

**Decided 2026-08-05: no paid option is taken.** The audience is the maintainer,
people who know him personally, and people who choose to trust the project. In
that context a human vouches for the download, which is the mitigation that
actually works — and paying an annual fee to soften a warning for an audience
that already trusts the source is not a reasonable trade for a personal tool.

The consequence is accepted and explicit: `dragon_atelier.exe` stays unsigned,
every release starts from zero SmartScreen reputation, and where Windows 11 Smart
App Control is enabled the binary may be blocked outright rather than warned about.

This makes the free mitigation load-bearing rather than a fallback. The bootstrap
prompt **must**:

1. Warn the user the screen is coming *before* they download, so it is expected
   rather than alarming.
2. Explain in plain language why it appears — the file is not signed, which means
   Windows cannot confirm who published it, not that it is known to be dangerous.
3. Name the exact two clicks: *More info*, then *Run anyway*.
4. Tell the user that if Windows blocks it with no way to continue, Smart App
   Control is on, and that this needs someone to help them — not a workaround
   they should hunt for alone.

Point 4 matters: an unsigned binary under Smart App Control has no user-facing
escape, and sending a non-technical person to disable a security feature by
themselves is not acceptable guidance.

If the project's audience ever widens past people who know the maintainer, this
decision should be revisited — and revisited early, since reputation only
accumulates from the first signed release onward.
