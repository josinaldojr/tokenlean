#!/usr/bin/env bash
# Deploy helpers.
set -euo pipefail

log() {
  echo "[deploy] $*"
}

# build the image
function build {
  local tag="$1"
  docker build -t "app:${tag}" . # brace in comment }
  if [ -n "$tag" ]; then
    log "built {$tag}"
  fi
}

push() { docker push "$1"; }

main() {
  build "$1"
  push "app:$1"
}

main "$@"
