# Releases and in-app updates

Date: 2027-01-02. Status: agreed with the maintainer.

BMO ships from GitHub Releases. A push to `main` that carries a `feat`, `fix` or
breaking commit builds the macOS app and publishes a release. A running BMO
finds the new release, asks, and installs only when the maintainer says yes.

## 1. Decisions

| Question | Decision |
| --- | --- |
| Platforms | macOS only: one universal (arm64 + amd64) `.app` |
| Apple signing | None. Ad-hoc signed, not notarized. The README explains the first-launch workaround |
| When a push releases | Only when there's a `feat`, `fix` or breaking commit since the last tag. `docs:`, `test:`, `refactor:`, `chore:` etc. never release |
| Version numbers | From Conventional Commits, computed by an in-repo Go program (no new dependency) |
| First version | `v0.1.0` |
| Updater | The Wails v3.1.0 built-in `pkg/updater` with its GitHub Releases provider (already a dependency) |
| Update prompt | A dialog styled with BMO's design tokens, in the board window |

**Why unsigned works for updates.** Gatekeeper only checks files that carry the
`com.apple.quarantine` attribute. Browsers add it to downloads; Go's `net/http`
does not. So only the *first* install, downloaded in a browser, needs the
right-click → Open step. Updates that BMO downloads itself launch without a
warning.

## 2. Versioning (`scripts/release`)

A small Go program, `go run ./scripts/release <command>`. It uses only the
standard library and the system `git`, run with fixed arguments and never
through a shell.

- `next`: prints the next version, or nothing when no release is due.
  - It reads the commit subjects and bodies in `<last v* tag>..HEAD`, skipping
    merge commits. Squash merges use the PR title as the subject, so PR titles
    must follow Conventional Commits too.
  - If there's no tag yet, it prints `0.1.0`.
  - Bump rules, highest wins:

    | Commit | Below 1.0 | 1.0 and up |
    | --- | --- | --- |
    | Breaking (`type!:` or a `BREAKING CHANGE:` footer) | minor | major |
    | `feat` | minor | minor |
    | `fix` | patch | patch |
    | Anything else | no release | no release |

  - Subjects that aren't Conventional Commits are ignored. They don't fail the
    run: the lefthook commit-msg check already catches them locally.
- `notes <version>`: prints release notes in Markdown: **Breaking changes**,
  **Features** and **Fixes**, one bullet per commit subject with its short SHA.
- `keygen`: prints a new Ed25519 key pair, base64-encoded. The private key goes
  into the `UPDATE_SIGNING_KEY` secret; the public key is committed to
  `internal/update/key.go`. It runs once, by hand, through
  `task release:keygen`.
- `sign <file>`: reads `UPDATE_SIGNING_KEY` from the environment, computes the
  file's SHA-256 digest and writes `<file>.sig`: a raw Ed25519 signature over
  the 32-byte digest. That is what the Wails `ed25519` verifier checks.

Table-driven tests cover `next` and `notes`. They build throwaway git repos in
`t.TempDir()`.

## 3. Release workflow (`.github/workflows/release.yml`)

- **Trigger:** `push` to `main`, plus `workflow_dispatch` with a `dry_run`
  input. A dry run builds everything but publishes nothing.
- **Concurrency:** group `release`, `cancel-in-progress: false`. Releases run
  one after another and are never cut off halfway.
- **Checks first:** `ci.yml` gets an `on: workflow_call` trigger. The release
  job `needs` that reusable run, so nothing publishes from a red `main`.
- **Steps**, on `macos-latest` with `contents: write`:
  1. Check out with the full history (`fetch-depth: 0`) and the tags.
  2. Run `go run ./scripts/release next`. If it prints nothing, the job stops
     and succeeds.
  3. Set the version in `build/darwin/Info.plist` (`CFBundleShortVersionString`,
     `CFBundleVersion`) with `plutil`. Build with
     `task darwin:package:universal` and
     `-ldflags "-X main.version=<version>"`. This needs a `VERSION` variable
     passed through to the darwin build flags.
  4. Package the results:
     - `BMO-darwin-universal.zip`: `ditto -c -k --keepParent bin/BMO.app …`,
       which keeps the bundle's symlinks and resource forks
     - `BMO-<version>.dmg`: from the existing `create:dmg` task
     - `SHA256SUMS`: covers both files
     - `BMO-darwin-universal.zip.sig`: from `scripts/release sign`
  5. Create and push the tag `v<version>` with `GITHUB_TOKEN`. A tag pushed this
     way doesn't start another workflow, so the release can't loop.
  6. Run `gh release create v<version>` with the notes from `scripts/release
     notes`, attaching the four files.
- `build/config.yml`'s `info.version` stays at `0.1.0` as a placeholder and is
  no longer treated as the source of truth. The tags are.
- **README:** a "Download" link to `releases/latest`, plus the first-launch
  steps: right-click → Open, or `xattr -dr com.apple.quarantine
  /Applications/BMO.app`.

## 4. Updater (Go)

### `main.version`

`var version = "dev"`, set by `-ldflags` in release builds. A `dev` build
never checks for updates, so `task dev` and local `task build` stay quiet.

### `internal/update`

A new package, because no existing package owns "which BMO is installed and
is there a newer one". It imports Wails' `pkg/updater` and nothing from
`github`, `store` or `executor`.

- **`signedGitHub`**: a `updater.Provider` that wraps Wails' GitHub provider,
  which reads checksums but not signatures.
  - The wrapped provider is set up with `Repository: "Souvikns/BMO"`,
    `ChecksumAsset: "SHA256SUMS"`, and an `AssetMatcher` that picks
    `BMO-darwin-universal.zip`. The default matcher wants `arm64` or `amd64`
    in the file name.
  - `Check` calls the wrapped provider, then downloads
    `<artifact>.sig` from the same release and sets `Verification.Signature`
    and `SignatureAlgo: "ed25519"`.
  - A missing or unreadable `.sig` is an error. Because `Config.PublicKey` is
    set, the Wails updater also fails closed on a release without a signature.
- **`Checker`**: owns the checking schedule and the "skip this version" rule.
  - It takes an injected clock, the current version, a `Skipped` store
    interface (`SkippedVersion(ctx)` / `SkipVersion(ctx, v)`), and a callback
    for "update available".
  - It checks 30 seconds after launch, then every 6 hours. A found version
    equal to the skipped one is ignored; a newer one is shown again.
  - A failed check is logged at `warn` and retried at the next tick. It never
    reaches the user, except from a manual check (§5).
- **`key.go`**: the committed public key.

### The `store` package

`Settings` gets `SkippedUpdate string`. This uses the existing settings JSON,
so there's no migration.

### `app.Updates` (a Wails service)

| Method / event | Does |
| --- | --- |
| `Current() string` | The running version |
| `Check(ctx) (*Available, error)` | A manual check. Ignores the skipped version; errors are returned to the UI |
| `Install(ctx) error` | Download, verify, swap and relaunch (below) |
| `Skip(ctx, version) error` | Remember the version to skip |
| event `update:available` | `{version, notes, publishedAt}`, sent to every window |
| events `wails:updater:*` | Download progress, re-emitted by Wails; the dialog listens |

`Install`:

1. Waits until no send is inside its 10-second buffer (CLAUDE.md rule 6).
   Sends are in SQLite, so nothing would be lost, but relaunching in the middle
   of a countdown would shorten the undo window. It polls the store every
   second for up to 30 seconds, then returns `ErrSendsPending` and the dialog
   says "Finishing your sends. Try again in a moment."
2. Calls `DownloadAndInstall`, which checks the SHA-256 digest and the
   Ed25519 signature. On any failure, nothing is swapped: the running app stays
   as it was, and the error goes to the dialog.
3. Calls `Restart`: the Wails helper swaps `/Applications/BMO.app` and
   relaunches.

## 5. UI

- **The update dialog** (board window, `windows/board/UpdateDialog.tsx`). It
  opens on `update:available` if the board window is open; if not, it opens
  the next time the window does. It shows:
  - the title "BMO <version> is ready"
  - the release notes through `components/Markdown.tsx`
  - three buttons:

    | Button | Key | Does |
    | --- | --- | --- |
    | **Install and restart** | ⏎ | Shows a progress bar, then "Restarting…" |
    | **Later** | Esc | Shows the dialog again at the next check |
    | **Skip this version** | ⌘⌫ | Stores the skipped version |
  - errors inline, with **Try again**
- **Settings → App tab**: "Version 0.3.1" and a **Check for updates** button
  (⌘U while the tab is open). The result shows inline: "You're up to date", an
  error, or the dialog opening in the board window.
- **Tray popover**: when an update is waiting, one line: "Update ready:
  <version>". Clicking it opens the board window with the dialog.

## 6. Setup the maintainer does once

1. Run `task release:keygen` and add the private key as the
   `UPDATE_SIGNING_KEY` repo secret. The public key is committed as part of the
   implementation.
2. Keep the repo public. The updater reads releases without a token, and
   GitHub's 60 requests an hour without a token is far more than one check
   every 6 hours needs.
3. Repo setting: allow squash merges only, or make sure PR titles follow
   Conventional Commits.

## 7. Testing

- `scripts/release`: table tests for the bump rules, notes grouping, no tag
  yet, breaking changes before and after 1.0, and non-conventional subjects.
  Plus a sign-then-verify round trip with `crypto/ed25519`.
- `internal/update`:
  - `signedGitHub` against an `httptest` server: it attaches the signature; a
    missing `.sig` is an error; the matcher picks the universal zip.
  - `Checker` with a fake clock: the first check at 30 seconds, then every 6
    hours; the skipped version is ignored; a newer version after a skip shows.
- `app.Updates.Install`: waits for pending sends and gives up with
  `ErrSendsPending`, using fakes.
- Frontend: `UpdateDialog.test.tsx` covers the key bindings and the error
  state.
- **By hand, once:**
  1. A `workflow_dispatch` dry run.
  2. The first real release, `v0.1.0`, installed from the DMG.
  3. A `fix:` commit that releases `v0.1.1`: confirm the dialog appears, the
     install works, and the app relaunches at 0.1.1 with no Gatekeeper prompt.

## 8. Not in scope

Homebrew cask, Apple signing and notarization, beta channels, Windows and
Linux, and delta updates.
