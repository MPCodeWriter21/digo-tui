#!/usr/bin/env bash
# Runs a command with the sandbox Go toolchain and a module cache it can build
# against. Run scripts/go-sandbox/setup.sh once per sandbox first.
#
#   bash scripts/go-sandbox/with-go.sh go build ./...
#   bash scripts/go-sandbox/with-go.sh go test -count=1 ./...
#   bash scripts/go-sandbox/with-go.sh make test        # make targets run from the repo root
#
# The modules that only live on golang.org / gopkg.in are repacked from GitHub
# mirrors, so their hashes never match backend/go.sum. That file is moved aside
# for the run and put back by a trap, so it survives failures and Ctrl-C and can
# never be committed as deleted.
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="${REPO:-$(cd "$HERE/../.." && pwd)}"

if [ ! -f /tmp/gobin/env.sh ]; then
  echo "no toolchain yet: run 'bash scripts/go-sandbox/setup.sh' first" >&2
  exit 1
fi
# shellcheck disable=SC1091
source /tmp/gobin/env.sh

if [ "${1:-}" = "make" ]; then
  WORKDIR="$REPO"                      # the Makefile lives at the repository root
else
  WORKDIR="${WITHGO_DIR:-$REPO/backend}"
fi
cd "$WORKDIR" || { echo "no such directory: $WORKDIR" >&2; exit 1; }

BACKUP="$(mktemp /tmp/go.sum.XXXXXX)"
restore() {
  if [ -f "$BACKUP" ]; then
    mv "$BACKUP" "$REPO/backend/go.sum"
  fi
}
trap restore EXIT INT TERM
[ -f "$REPO/backend/go.sum" ] && mv "$REPO/backend/go.sum" "$BACKUP"

"$@"
