#!/bin/sh
set -eu

unset CDPATH COMPOSE_FILE COMPOSE_PROFILES COMPOSE_ENV_FILES COMPOSE_DISABLE_ENV_FILE
cd "$(dirname "$0")/.."
root=$(mktemp -d)
trap 'rm -r "$root"' EXIT
cp automa VERSION "$root/"
cd "$root"
mkdir caller
cd caller

test "$(../automa --version)" = "automa v$(cat ../VERSION)"
../automa list > projects
test ! -s projects
if ../automa check > output 2>&1; then
    echo "An empty checkout passed validation." >&2
    exit 1
fi
grep -q 'No projects' output

mkdir ../demo ../other
cat > ../demo/compose.yaml <<'YAML'
services:
  web:
    image: ${AUTOMA_TEST_IMAGE:?Set AUTOMA_TEST_IMAGE}
  worker:
    image: busybox
    profiles: [jobs]
YAML
printf 'AUTOMA_TEST_IMAGE=wrong-source\n' > .env
unset AUTOMA_TEST_IMAGE
test "$(../automa list)" = demo
if ../automa check > output 2>&1; then
    echo "An unset required variable passed validation." >&2
    exit 1
fi
grep -q AUTOMA_TEST_IMAGE output

printf 'AUTOMA_TEST_IMAGE=alpine\n' > ../demo/.env
../automa check
test "$(../automa demo config --images)" = alpine
test "$(../automa demo --profile jobs config --images worker)" = busybox

printf 'services: {db: {image: postgres, profiles: [manual]}}\n' > ../other/compose.yaml
if ../automa check > output 2>&1; then
    echo "A project with no active services passed validation." >&2
    exit 1
fi
grep -q other output
grep -q 'no active services' output

if ../automa demo config unknown > output 2>&1; then
    echo "The CLI ignored a Compose error." >&2
    exit 1
fi
grep -q unknown output

if ../automa ../demo config --services > output 2>&1; then
    echo "The CLI accepted a path outside the project list." >&2
    exit 1
fi
grep -q 'Invalid project name' output

export COMPOSE_FILE="$PWD/../other/compose.yaml"
export COMPOSE_PROJECT_NAME=other
test "$(../automa demo config --services)" = web
../automa demo config > output
grep -q '^name: demo$' output
