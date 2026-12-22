#!/usr/bin/env bash
# Runs buildheft for action.yml. All input comes from BH_* variables.
set -euo pipefail

tmp="$(mktemp -d)"
exe=""
[ "${RUNNER_OS:-}" = Windows ] && exe=.exe
(cd "$BH_ACTION" && go build -o "$tmp/buildheft$exe" .)

args=(--html "$BH_HTML" --json "$BH_SNAPSHOT" --markdown "$tmp/summary.md")
[ -n "$BH_UNITY_LOG" ] && args+=(--unity-log "$BH_UNITY_LOG")
[ -n "$BH_MAX_SIZE" ] && args+=(--max-size "$BH_MAX_SIZE")
if [ -n "$BH_BASE" ] && [ -e "$BH_BASE" ]; then
  args+=(--base "$BH_BASE")
  [ -n "$BH_MAX_GROWTH" ] && args+=(--max-growth "$BH_MAX_GROWTH")
  [ -n "$BH_MAX_UPDATE" ] && args+=(--max-update "$BH_MAX_UPDATE")
elif [ -n "$BH_BASE$BH_MAX_GROWTH$BH_MAX_UPDATE" ]; then
  echo "::notice title=buildheft::No older build was found, so there is no comparison and no growth or update limit this time."
fi

code=0
"$tmp/buildheft$exe" "${args[@]}" -- "$BH_PATH" || code=$?
[ "$code" -gt 1 ] && exit "$code"

{
  [ "$code" = 0 ] && echo "result=ok" || echo "result=over"
  echo "html=$BH_HTML"
  echo "snapshot=$BH_SNAPSHOT"
} >> "$GITHUB_OUTPUT"
cat "$tmp/summary.md" >> "$GITHUB_STEP_SUMMARY"

if [ "$BH_COMMENT" = true ] && [ -n "$BH_PR" ]; then
  mark="<!-- buildheft -->"
  { echo "$mark"; cat "$tmp/summary.md"; } > "$tmp/comment.md"
  comments="repos/$GITHUB_REPOSITORY/issues/$BH_PR/comments"
  post() {
    local id
    id="$(gh api --paginate "$comments" --jq ".[] | select(.user.type == \"Bot\" and (.body | startswith(\"$mark\"))) | .id" | head -n 1)" || return 1
    if [ -n "$id" ]; then
      gh api -X PATCH "repos/$GITHUB_REPOSITORY/issues/comments/$id" -F "body=@$tmp/comment.md" > /dev/null
    else
      gh api "$comments" -F "body=@$tmp/comment.md" > /dev/null
    fi
  }
  # A pull request from a fork has no write access. The size check still counts.
  post || echo "::warning title=buildheft::The pull request comment could not be posted. The summary is on the run page."
fi

exit "$code"
