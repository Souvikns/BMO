#!/bin/sh
# Rejects commit messages that credit an AI assistant as an author.
# BMO commits have one author: the maintainer. Run by lefthook on commit-msg.
if grep -Eiq '^co-authored-by:.*(claude|anthropic|opencode|openai|copilot|noreply@anthropic\.com)|generated with \[?claude' "$1"; then
  echo "commit-msg: remove the AI attribution line (Co-Authored-By / Generated with) and commit again." >&2
  exit 1
fi
