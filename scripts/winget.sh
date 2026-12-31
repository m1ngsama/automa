#!/usr/bin/env bash
set -euo pipefail
unset CDPATH

if [[ $# != 2 ]]; then
    echo "Usage: scripts/winget.sh ASSETS_DIRECTORY NEW_DIRECTORY" >&2
    exit 1
fi
assets=$1
out=$2
version=$(cat "$(dirname "$0")/../VERSION")
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "Invalid VERSION" >&2; exit 1; }
id=m1ngsama.automa
schema=1.28.0
repo=https://github.com/m1ngsama/automa
base=$repo/releases/download/v$version

digest() {
    local file=automa-windows-$1.zip hash
    unzip -tq "$assets/$file" automa.exe >&2 || return 1
    hash=$(shasum -a 256 < "$assets/$file" | awk '{print $1}') || return 1
    jq -e --arg version "$version" --arg arch "$2" --arg url "$base/$file" --arg hash "$hash" '
        .version == $version and .bin == "automa.exe" and
        .architecture[$arch].url == $url and .architecture[$arch].hash == $hash
    ' "$assets/automa.json" >/dev/null || {
        echo "$file does not match the release manifest for v$version." >&2
        return 1
    }
    printf '%s' "$hash" | tr 'a-f' 'A-F'
}

x64=$(digest amd64 64bit)
arm64=$(digest arm64 arm64)
mkdir "$out"

cat > "$out/$id.yaml" <<EOF
PackageIdentifier: $id
PackageVersion: $version
DefaultLocale: en-US
ManifestType: version
ManifestVersion: $schema
EOF

cat > "$out/$id.installer.yaml" <<EOF
PackageIdentifier: $id
PackageVersion: $version
InstallerType: zip
NestedInstallerType: portable
NestedInstallerFiles:
- RelativeFilePath: automa.exe
  PortableCommandAlias: automa
Commands:
- automa
Installers:
- Architecture: x64
  InstallerUrl: $base/automa-windows-amd64.zip
  InstallerSha256: $x64
- Architecture: arm64
  InstallerUrl: $base/automa-windows-arm64.zip
  InstallerSha256: $arm64
ManifestType: installer
ManifestVersion: $schema
EOF

cat > "$out/$id.locale.en-US.yaml" <<EOF
PackageIdentifier: $id
PackageVersion: $version
PackageLocale: en-US
Publisher: m1ngsama
PackageName: automa
PackageUrl: $repo
License: MIT
LicenseUrl: $repo/blob/v$version/LICENSE
ShortDescription: Search native packages and manage Docker Compose projects.
ManifestType: defaultLocale
ManifestVersion: $schema
EOF
