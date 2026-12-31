#!/bin/sh
set -eu

unset CDPATH
assets=$(cd "${1:?Pass the release assets directory}" && pwd)
version=$(cat "$(dirname "$0")/../VERSION")
base=https://github.com/m1ngsama/automa/releases/download/v$version
cd "$assets"
shasum -a 256 -c SHA256SUMS
jq -e --arg version "$version" --arg base "$base" \
    --arg amd64 "$(awk '$2 == "automa-windows-amd64.zip" {print $1}' SHA256SUMS)" \
    --arg arm64 "$(awk '$2 == "automa-windows-arm64.zip" {print $1}' SHA256SUMS)" '
    .version == $version and .bin == "automa.exe" and
    .architecture["64bit"] == {url: ($base + "/automa-windows-amd64.zip"), hash: $amd64} and
    .architecture.arm64 == {url: ($base + "/automa-windows-arm64.zip"), hash: $arm64}
' automa.json >/dev/null
unzip -tq automa-windows-amd64.zip automa.exe
unzip -tq automa-windows-arm64.zip automa.exe

root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
export HOME="$root/new user"
bin="$HOME/.local/bin"
mkdir "$root/bin"
export PATH="$root/bin:$bin:$PATH"
export url
url="$base/automa-$(go env GOOS)-$(go env GOARCH).zip"
export archive="$root/package.zip"
cp "${url##*/}" "$archive"
cat > "$root/bin/curl" <<'CURL'
#!/bin/sh
set -eu
while [ "$1" != "-o" ]; do shift; done
test "$3" = "$url"
cp "$archive" "$2"
CURL
chmod +x "$root/bin/curl"

sh install.sh
test "$(automa --version)" = "automa v$version"
sh install.sh
test "$(automa --version)" = "automa v$version"

rm "$bin/automa"
printf 'another program\n' > "$bin/automa"
if sh install.sh > "$root/log" 2>&1; then
    echo "The installer replaced an existing command." >&2
    exit 1
fi
grep -q 'Refusing to replace' "$root/log"
test "$(cat "$bin/automa")" = "another program"

rm "$bin/automa"
printf 'damaged download' > "$archive"
if sh install.sh > "$root/log" 2>&1; then
    echo "The installer accepted a damaged download." >&2
    exit 1
fi
grep -q 'SHA-256 mismatch' "$root/log"
test ! -e "$bin/automa"
