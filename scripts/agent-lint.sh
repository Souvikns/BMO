#!/bin/sh
# Lints the file a coding agent just edited and reports problems back to it.
# Called by the Claude Code PostToolUse hook with the hook's JSON on stdin.
# Exit 2 sends stderr to the agent so it fixes the issue in the same session.
f=$(jq -r '.tool_response.filePath // .tool_input.file_path // empty')
[ -n "$f" ] && [ -f "$f" ] || exit 0
root=$(git -C "$(dirname "$f")" rev-parse --show-toplevel 2>/dev/null) || exit 0

case "$f" in
  *.go)
    out=$(cd "$root" && golangci-lint run "./$(dirname "${f#"$root"/}")" 2>&1) ;;
  "$root"/frontend/*.ts | "$root"/frontend/*.tsx | "$root"/frontend/*.css | "$root"/frontend/*.json)
    out=$(cd "$root/frontend" && npx biome check "$f" 2>&1) ;;
  *) exit 0 ;;
esac

if [ $? -ne 0 ]; then
  echo "Lint failed for $f — fix these before moving on:" >&2
  echo "$out" >&2
  exit 2
fi
