#!/usr/bin/env bash
# Builds our bot image and plays matches exactly as the ladder does, with the
# official ladder runner (gameHostRepo/ladder: a fresh server container, one
# container per bot, private network, 1 CPU and 256 MB per bot, read-only
# filesystem, 5-minute time budget, crashed bots forfeited).
#
#   scripts/ladder_test.sh                  smoke test (1 player) + a 2-player match
#   scripts/ladder_test.sh --committed      build from the last commit (git archive), like the ladder
#   scripts/ladder_test.sh -- random a=<image> b=<image>...   any match
#
# Needs Docker and Go. Reports and bot logs go to runs/ladder_test/.
# OFFLINE=1 (automatic behind an HTTPS proxy, e.g. in a cloud sandbox): Go
# modules are downloaded on the host and given to the builds, for machines
# where containers cannot reach the internet. Otherwise the production
# Dockerfile is built exactly as the ladder builds it.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$(pwd)
OUT="$ROOT/runs/ladder_test"
mkdir -p "$OUT"
OFFLINE=${OFFLINE:-$([[ -n "${HTTPS_PROXY:-}" ]] && echo 1 || echo 0)}

COMMITTED=0
if [[ "${1:-}" == "--committed" ]]; then COMMITTED=1; shift; fi

MODCACHE="${XDG_CACHE_HOME:-$HOME/.cache}/hive-ladder-test/modcache"
echo "== downloading Go modules on the host"
(cd gameHostRepo && GOMODCACHE="$MODCACHE" GOFLAGS=-mod=mod go mod download)
GOMODCACHE="$MODCACHE" go mod download

echo "== building the arena server image (hive-arena-server)"
docker build -q --build-context modcache="$MODCACHE" -t hive-arena-server -f scripts/server.Dockerfile gameHostRepo >/dev/null

echo "== building our bot image (hive-bot:test)"
CTX="$ROOT"
if [[ $COMMITTED == 1 ]]; then
  CTX="$OUT/context"
  rm -rf "$CTX" && mkdir -p "$CTX"
  git archive HEAD | tar -x -C "$CTX"
fi
if [[ $OFFLINE == 1 ]]; then
  # The production Dockerfile, with the host's module cache
  sed '/^WORKDIR \/src$/a COPY --from=modcache . /go/pkg/mod\nENV GOPROXY=off GOFLAGS=-mod=mod' "$CTX/Dockerfile" > "$OUT/bot.offline.Dockerfile"
  docker build -q --build-context modcache="$MODCACHE" -f "$OUT/bot.offline.Dockerfile" -t hive-bot:test "$CTX" >/dev/null
else
  docker build -q -t hive-bot:test "$CTX" >/dev/null
fi
docker image ls hive-bot:test --format '   image size: {{.Size}}'

match() {
  local name=$1; shift
  echo "== match $name: $*"
  mkdir -p "$OUT/$name-logs"
  (cd gameHostRepo && go run ./ladder match -report "$OUT/$name.report.json" -logs "$OUT/$name-logs" "$@")
}

if [[ "${1:-}" == "--" ]]; then
  shift
  match custom "$@"
else
  match smoke random me=hive-bot:test
  match duel random a=hive-bot:test b=hive-bot:test
fi
echo "== reports and logs in $OUT"
