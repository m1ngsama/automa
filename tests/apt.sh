#!/bin/sh
set -eu

container=$(docker run -d --network none debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c sleep 300)
trap 'docker rm -f "$container" >/dev/null' EXIT
docker cp "${1:?Pass the Linux automa binary}" "$container:/usr/local/bin/automa"
docker exec -i "$container" sh -eu <<'DEBIAN'
mkdir -p /repo /package/DEBIAN /package/usr/share/automa-test
export APT_CONFIG=/tmp/apt-test.conf
printf '%s\n' 'Dir::Etc::SourceList "/tmp/test.list";' 'Dir::Etc::SourceParts "-";' > "$APT_CONFIG"
echo 'deb [trusted=yes] file:/repo ./' > /tmp/test.list

publish() {
    cat > /package/DEBIAN/control <<EOF
Package: automa-test
Version: $1
Architecture: all
Maintainer: Test <test@example.org>
Description: Offline package lifecycle test
EOF
    echo "$1" > /package/usr/share/automa-test/version
    file="automa-test_$1.deb"
    dpkg-deb --build /package "/repo/$file"
    (
        cd /repo
        cat /package/DEBIAN/control
        echo "Filename: $file"
        echo "Size: $(stat -c %s "$file")"
        echo "SHA256: $(sha256sum "$file" | cut -d ' ' -f1)"
        echo
    ) > /repo/Packages
    apt-get -qq update -o APT::Update::Error-Mode=any
    automa sync apt
}

publish 1.0
echo 'brew:example | apt:automa-test' > tools.txt
automa plan --file tools.txt
test ! -e /usr/share/automa-test/version
automa --yes apply tools.txt
test "$(cat /usr/share/automa-test/version)" = 1.0
automa apply tools.txt </dev/null > repeat
grep -q 'Skip .*apt:automa-test' repeat
publish 2.0
automa --yes update apt:automa-test
test "$(cat /usr/share/automa-test/version)" = 2.0
printf 'y\n' | automa --yes remove apt:automa-test
test ! -e /usr/share/automa-test/version
DEBIAN
