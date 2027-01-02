# BMO

<p align="center">
  <img src="art.gif" alt="BMO" width="300">
</p>

Your maintainer sidekick. BMO reads every issue and PR, drafts the triage, and waits for your OK

## Download

Get `BMO-<version>.dmg` from the [latest release](https://github.com/Souvikns/BMO/releases/latest)
and drag BMO into Applications. It runs on macOS 12 or later, on Apple Silicon and Intel.

BMO isn't signed with an Apple Developer ID yet, so macOS blocks it the first time you open it.
Either right-click BMO in Applications and choose **Open**, or run:

```sh
xattr -dr com.apple.quarantine /Applications/bmo.app
```

After that, BMO updates itself. When a new version is out it asks first, and it installs only
when you say yes. **Check for Updates…** is in the menu bar icon's right-click menu.

## Releases

A push to `main` that includes a `feat:`, `fix:` or breaking (`feat!:`) commit publishes a new
release. Anything else (`docs:`, `test:`, `refactor:`, `chore:`) doesn't. Squash merges use the
PR title as the commit message, so PR titles follow Conventional Commits too.
