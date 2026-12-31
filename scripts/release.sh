#!/usr/bin/env bash
set -euo pipefail
unset CDPATH

if [[ $# -lt 1 || $# -gt 2 || ( $# == 2 && ${2-} != --draft ) ]]; then
    echo "Usage: scripts/release.sh NEW_DIRECTORY [--draft]" >&2
    exit 1
fi
out=$1
root=$(cd "$(dirname "$0")/.." && pwd)
"$root/scripts/package.sh" "$out"
"$root/tests/distribution.sh" "$out/assets"
"$root/scripts/winget.sh" "$out/assets" "$out/winget"
if [[ $# == 1 ]]; then exit 0; fi

out=$(cd "$out" && pwd)
cd "$root"
tag=v$(cat VERSION)
repo=m1ngsama/automa
head=$(git rev-parse HEAD)
if [[ -n $(git status --porcelain) || $(git rev-parse "$tag^{commit}") != "$head" ]]; then
    echo "Check out the clean release tag $tag before creating a draft." >&2
    exit 1
fi
remote=$(git ls-remote "https://github.com/$repo.git" "refs/tags/$tag" "refs/tags/$tag^{}")
if ! grep -q "^${head}[[:space:]]" <<< "$remote"; then
    echo "The remote tag $tag must point to $head." >&2
    exit 1
fi
cmp Formula/automa.rb "$out/automa.rb"
awk -v version="${tag#v}" '
    /^## / { if (selected) exit; selected = $2 == version; next }
    selected { print }
' CHANGELOG.md > "$out/notes.md"
test -s "$out/notes.md"
gh release create "$tag" --repo "$repo" --verify-tag --draft --title "automa $tag" \
    --notes-file "$out/notes.md" "$out/assets/"*
