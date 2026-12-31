#!/bin/sh
set -eu

unset CDPATH
cd "$(dirname "$0")/.."
root=$(mktemp -d)
trap 'rm -r "$root"' EXIT
export AUTOMA_CACHE_DIR="$root/empty cache"
mkdir "$root/bin"
cat > "$root/bin/brew" <<'BREW'
#!/bin/sh
case "$*" in
    "list --formula --installed-on-request --full-name") echo fd ;;
    "list --formula --versions") echo 'fd 10.0' ;;
    *) echo "Unexpected brew arguments: $*" >&2; exit 9 ;;
esac
BREW
chmod +x "$root/bin/brew"

isolated_automa() {
    PATH="$root/bin" ./automa "$@"
}

isolated_automa export --portable brew > "$root/tools.txt"
grep -q '^brew:fd | .*apt:fd-find' "$root/tools.txt"
test ! -e "$AUTOMA_CACHE_DIR"
isolated_automa diff "$root/tools.txt" > "$root/matched"
grep -q '1 installed, 0 missing' "$root/matched"
isolated_automa apply "$root/tools.txt" </dev/null > "$root/repeat"
grep -q 'Skip .*brew:fd' "$root/repeat"

printf 'winget:Git.Git\n' >> "$root/tools.txt"
result=0
isolated_automa --json diff "$root/tools.txt" > "$root/diff.json" 2> "$root/errors" || result=$?
test "$result" -eq 2
test ! -s "$root/errors"
grep -q '"status":"installed"' "$root/diff.json"
grep -q '"status":"unavailable"' "$root/diff.json"
isolated_automa diff --missing "$root/tools.txt" > "$root/missing" 2> "$root/errors"
test ! -s "$root/missing"
grep -q 'Skipped line 2' "$root/errors"

printf 'apt:--invalid\n' >> "$root/tools.txt"
result=0
isolated_automa --json diff "$root/tools.txt" > "$root/invalid" 2> "$root/errors" || result=$?
test "$result" -eq 1
test ! -s "$root/invalid"
grep -q 'line 3' "$root/errors"
