#!/usr/bin/env bash
# Tests run.sh with a stand-in for the gh command.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
cd "$work"
mkdir bin old new
head -c 1000 /dev/zero > old/game.pak
head -c 3000 /dev/zero > new/game.pak
cat > bin/gh <<'GH'
#!/usr/bin/env bash
echo "$*" >> "$GH_CALLS"
[ "${GH_FAIL:-}" = 1 ] && exit 1
case "$*" in *--paginate*) echo "${GH_EXISTING:-}" ;; esac
GH
chmod +x bin/gh
export PATH="$work/bin:$PATH" GH_CALLS="$work/calls" GITHUB_REPOSITORY=o/r BH_ACTION="$root"

try() { # name, expected code, then VAR=value settings
  local name="$1" want="$2" code=0
  shift 2
  : > calls; : > output; : > summary
  env GITHUB_OUTPUT="$work/output" GITHUB_STEP_SUMMARY="$work/summary" BH_PATH=new BH_BASE= BH_UNITY_LOG= \
    BH_MAX_SIZE= BH_MAX_GROWTH= BH_MAX_UPDATE= BH_HTML=r.html BH_SNAPSHOT=s.json BH_COMMENT=false BH_PR= "$@" \
    bash "$root/action/run.sh" > log 2>&1 || code=$?
  if [ "$code" != "$want" ]; then echo "FAIL $name: exit code $code, want $want"; cat log; exit 1; fi
}
has() { grep -qF -- "$2" "$1" || { echo "FAIL: $1 lacks: $2"; cat "$1"; exit 1; }; }

try "no base" 0
has output "result=ok"; has summary "Build size"; [ -s r.html ] && [ -s s.json ]
try "base not there yet" 0 BH_BASE=missing.json BH_MAX_GROWTH=1
has log "::notice"
try "over the growth limit" 1 BH_BASE=old BH_MAX_GROWTH=5%
has output "result=over"; has summary "❌ Growth"
try "bad input" 2 BH_MAX_SIZE=lots
try "first comment" 0 BH_COMMENT=true BH_PR=7
has calls "api repos/o/r/issues/7/comments -F"
try "later comment" 0 BH_COMMENT=true BH_PR=7 GH_EXISTING=42
has calls "api -X PATCH repos/o/r/issues/comments/42"
try "comment refused" 0 BH_COMMENT=true BH_PR=7 GH_FAIL=1
has log "::warning"
mkdir -- "-odd name"; cp new/game.pak "./-odd name/"
try "path that looks like an option" 0 "BH_PATH=-odd name"
echo "action tests passed"
