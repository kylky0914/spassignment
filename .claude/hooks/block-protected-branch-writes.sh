#!/bin/bash
# PreToolUse(Bash) guard — enforces docs/agents/git-flow.md mechanically.
#
# Exit 2 blocks the command and shows stderr to the agent; exit 0 allows it.
# Fails OPEN (exit 0) on any parsing problem: a broken guard must not wedge the
# session. Branch protection on the remote is the real backstop.
#
# Adapted from the mattpocock-skills `git-guardrails-claude-code` skill, which
# uses `jq`. jq is not installed here, so JSON is parsed with python3.

set -uo pipefail

PROTECTED_BRANCHES="main staging"
GUARD_NAME="block-protected-branch-writes"

payload=$(cat)

cmd=$(printf '%s' "$payload" | python3 -c '
import json, sys
try:
    print(json.load(sys.stdin).get("tool_input", {}).get("command", ""))
except Exception:
    print("")
' 2>/dev/null) || exit 0

# Cheap exits first: the guard runs on every single Bash call.
[ -z "$cmd" ] && exit 0
case "$cmd" in
  *git*) ;;
  *) exit 0 ;;
esac

block() {
  echo "BLOCKED by .claude/hooks/${GUARD_NAME}.sh" >&2
  echo "$1" >&2
  echo "Rules: docs/agents/git-flow.md. If the user explicitly asked for this, ask them to run it themselves." >&2
  exit 2
}

matches() {
  printf '%s' "$cmd" | grep -qE "$1"
}

# 1. Destructive operations — blocked on every branch.
destructive_patterns=(
  'reset[[:space:]]+--hard'
  'clean[[:space:]]+-[a-zA-Z]*f'
  'branch[[:space:]]+-D'
  'checkout[[:space:]]+\.'
  'restore[[:space:]]+\.'
  'push[[:space:]].*--force'
  'push[[:space:]].*-f([[:space:]]|$)'
)
for pattern in "${destructive_patterns[@]}"; do
  if matches "git[[:space:]].*${pattern}"; then
    block "'$cmd' is a destructive git operation."
  fi
done

# 2. Pushes that name a protected branch, wherever HEAD is.
for branch in $PROTECTED_BRANCHES; do
  if matches "git[[:space:]]+push.*[[:space:]]${branch}([[:space:]]|:|$)"; then
    block "Pushing to '${branch}' is not allowed — it is a protected branch. Open a PR instead."
  fi
done

# 3. History-writing commands while HEAD is on a protected branch.
current=$(git -C "${CLAUDE_PROJECT_DIR:-.}" rev-parse --abbrev-ref HEAD 2>/dev/null) || exit 0
[ -z "$current" ] && exit 0

for branch in $PROTECTED_BRANCHES; do
  [ "$current" = "$branch" ] || continue
  if matches 'git[[:space:]]+(commit|merge|rebase)([[:space:]]|$)'; then
    block "HEAD is on protected branch '${branch}'. Cut a feature branch off staging first."
  fi
  if matches 'git[[:space:]]+push([[:space:]]|$)'; then
    block "HEAD is on protected branch '${branch}', so this push would target it. Open a PR instead."
  fi
done

exit 0
