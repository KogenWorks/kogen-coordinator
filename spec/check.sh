#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d "${TMPDIR:-/tmp}/kogen-spec.XXXXXX")
trap 'chmod -R u+w "$tmp"; rm -rf "$tmp"' EXIT
cache=${GOCACHE:-}
modules=${GOMODCACHE:-}
if [ -n "$(ls -A "${HOME:-/nonexistent}" 2>/dev/null)" ]; then
  PATH="$(go env GOROOT)/bin:$PATH"
  cache=$(go env GOCACHE)
  modules=$(go env GOMODCACHE)
  [ -d "$cache" ] || cache=
fi
if [ -z "$modules" ]; then
  go_mod=$(go env GOMODCACHE 2>/dev/null || true)
  if [ -n "$go_mod" ] && [ -d "$go_mod" ]; then
    modules=$go_mod
  elif [ -n "${GOPATH:-}" ] && [ -d "$GOPATH/pkg/mod" ]; then
    modules="$GOPATH/pkg/mod"
  else
    user_home=$(awk -F: -v u="$(id -un)" '$1==u {print $6}' /etc/passwd 2>/dev/null || true)
    if [ -n "$user_home" ] && [ -d "$user_home/go/pkg/mod" ]; then
      modules="$user_home/go/pkg/mod"
    fi
  fi
fi
mkdir "$tmp/home" "$tmp/work"
export HOME="$tmp/home" TMPDIR="$tmp/work" GOTMPDIR="$tmp/work" GOCACHE="${cache:-$tmp/cache}"
[ -z "$modules" ] || export GOMODCACHE="$modules"
export GOFLAGS='-mod=readonly -trimpath' GOPROXY=off GOTOOLCHAIN=local
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_CONFIG_PARAMETERS
go vet -tags spec ./spec
go test -count=1 -tags spec ./spec
