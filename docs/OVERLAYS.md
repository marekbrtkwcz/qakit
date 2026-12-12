# External Team Overlays (`--overlay`)

External overlays let a QA or platform team layer organization-specific skills, agent roles, and repository files on top of `qakit`'s built-in `core/` bundle — without forking `qakit`.

## 1. Directory Layout

An overlay is either a local directory or a Git repository with any combination of these four directories:

```text
my-team-overlay/
├── skills/
│   └── team-auth/
│       └── SKILL.md          # Managed skill distributed to every active adapter
├── agents/
│   └── qa-payments.md        # Managed role distributed to every active adapter
├── files/
│   └── docs/
│       └── PLAYBOOK.md       # Unmanaged (managed: false) — seeded once, never overwritten
└── managed/
    └── .github/
        └── CODEOWNERS        # Managed (managed: true) — kept in sync via SHA-256
```

### Security Invariants
- **No symlinks or special files:** Every path component inside `skills/`, `agents/`, `files/`, and `managed/` is `lstat`-checked. Symlinks, FIFOs, sockets, and devices are rejected before any file is written.
- **No path traversal:** Skill/agent names and relative file paths escaping the target repository abort the run.
- **No Git option injection:** Repository URLs, `#ref` suffixes, and commit SHAs starting with `-` are rejected before `git` is invoked, and `--` always terminates option parsing.

## 2. Local Development & Testing

Test your overlay against a disposable repo before pushing it to Git:

```bash
qakit init --preset ai-overlay --overlay ../my-team-overlay --adapters all --dry-run --dir /tmp/test-repo
qakit init --preset ai-overlay --overlay ../my-team-overlay --adapters all --dir /tmp/test-repo
qakit status --dir /tmp/test-repo --plain
```

## 3. Pinning a Remote Git Overlay

Attach a Git overlay (with an optional `#branch` or `#tag` suffix):

```bash
qakit init --preset web-e2e --overlay https://github.com/acme/qa-overlay.git#main --dir .
```

`qakit` writes `.qakit.overlay.lock` pinning the exact 40-character commit SHA and caches the clone keyed by `(source, commit)`:

- **`qakit status`, `qakit diff`, `qakit sync`, Git hooks, and `qakit mcp`** always stay on the pinned commit and work **100% offline** when the cache is warm.
- **CI / non-interactive environments:** pass `--yes` when a cold cache needs to fetch the pinned commit from Git.
- **Clearing an overlay:** run `qakit init --overlay none` to detach the overlay and remove `.qakit.overlay.lock`.

### Requiring Signed Overlay Commits
The commit pin guarantees *which* overlay content you get; a signature also proves *who* authored it. Opt in per repository by adding to `.qakit.json` (preserved by `sync`):

```json
{ "overlayRequireSigned": true }
```

Every remote overlay commit then has to pass `git verify-commit` before its content is applied — on a fresh fetch and on a cache hit (a cache populated before the policy was enabled is verified too). Trust comes from your git configuration: the GPG keyring, or `gpg.ssh.allowedSignersFile` for SSH-signed commits. An unsigned or untrusted commit aborts `init`/`sync`/`status`/`overlay update` and is never published to the overlay cache. Local directory overlays are not affected.

## 4. Checking & Updating the Pin

Check whether upstream has a newer commit without modifying `.qakit.overlay.lock` or any repository files:

```bash
# 100% offline: inspect pinned commit and local cache state
qakit overlay status --dir .

# Read-only upstream check via `git ls-remote` (exits with code 2 when outdated)
qakit overlay status --check --yes --dir .
```

When you are ready to advance the pin and re-sync managed files:

```bash
qakit overlay update --dir .
```

Only `qakit overlay update` moves `.qakit.overlay.lock` forward; stale cached clones for older commits of the same source are pruned automatically.
