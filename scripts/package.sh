#!/usr/bin/env bash
set -euo pipefail
unset CDPATH ZIPOPT
export LC_ALL=C TZ=UTC CGO_ENABLED=0
umask 022

mkdir "${1:?Usage: scripts/package.sh NEW_DIRECTORY}"
out=$(cd "$1" && pwd)
mkdir "$out/assets"
cd "$(dirname "$0")/.."
version=$(cat VERSION)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "Invalid VERSION" >&2; exit 1; }
repo=https://github.com/m1ngsama/automa
base=$repo/releases/download/v$version
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
cp LICENSE "$stage/"
goroot=$(go env GOROOT)
go_license=$goroot/LICENSE
if [[ ! -f $go_license ]]; then go_license=$goroot/../LICENSE; fi
installer=$PWD/scripts/install.sh.in
for os in darwin linux windows; do
    bin=automa
    if [[ $os == windows ]]; then bin=automa.exe; fi
    for arch in amd64 arm64; do
        export GOOS=$os GOARCH=$arch
        go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$stage/$bin" .
        go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' . |
            sort -u > "$stage/modules"
        {
            cat "$go_license"
            while read -r name dir; do
                printf '\n%s\n' "$name"
                cat "$dir"/LICENSE*
            done < "$stage/modules"
        } > "$stage/THIRD-PARTY-NOTICES"
        (
            cd "$stage"
            # ZIP stores modification times even with -X.
            touch -t 200001010000 "$bin" LICENSE THIRD-PARTY-NOTICES
            zip -Xq "$out/assets/automa-$os-$arch.zip" "$bin" LICENSE THIRD-PARTY-NOTICES
        )
    done
done

cd "$out/assets"
shasum -a 256 automa-*.zip > SHA256SUMS
digest() {
    awk -v file="automa-$1.zip" '$2 == file { print $1 }' SHA256SUMS
}

cat > automa.json <<EOF
{
    "version": "$version",
    "description": "Search native packages and manage Docker Compose projects",
    "homepage": "$repo",
    "license": "MIT",
    "architecture": {
        "64bit": {
            "url": "$base/automa-windows-amd64.zip",
            "hash": "$(digest windows-amd64)"
        },
        "arm64": {
            "url": "$base/automa-windows-arm64.zip",
            "hash": "$(digest windows-arm64)"
        }
    },
    "bin": "automa.exe"
}
EOF

{
    cat <<EOF
class Automa < Formula
  desc "Search native packages and manage Docker Compose projects"
  homepage "$repo"
  version "$version"
  license "MIT"
EOF
    for os in darwin linux; do
        cat <<EOF

  on_${os/darwin/macos} do
    on_arm do
      url "$base/automa-$os-arm64.zip"
      sha256 "$(digest "$os-arm64")"
    end
    on_intel do
      url "$base/automa-$os-amd64.zip"
      sha256 "$(digest "$os-amd64")"
    end
  end
EOF
    done
    cat <<'EOF'

  def install
    bin.install "automa"
    pkgshare.install "THIRD-PARTY-NOTICES"
  end

  test do
    assert_equal "automa v#{version}", shell_output("#{bin}/automa --version").strip
  end
end
EOF
} > "$out/automa.rb"

sed -e "s|@base@|$base|" \
    -e "s/@linux-amd64@/$(digest linux-amd64)/" \
    -e "s/@linux-arm64@/$(digest linux-arm64)/" \
    -e "s/@darwin-amd64@/$(digest darwin-amd64)/" \
    -e "s/@darwin-arm64@/$(digest darwin-arm64)/" "$installer" > install.sh
shasum -a 256 automa.json install.sh >> SHA256SUMS
