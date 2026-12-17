# shellcheck shell=bash
# Shared lines of the real-data release gates (tools/realdata-compile.sh, tools/realdata-binary.sh;
# TIDY-V05, owed 168). Sourced, never run: the sourcing script has set -euo pipefail and defines
# SERVICES, the services whose go.mod and go.sum a scratch project needs.

# rd_copy_project <sovereign> <dest>: copies Resource without its heavy asset trees, Source without
# its build output and each service's go.mod and go.sum into <dest>/{Resource,Source,services}, with
# the layout the project's relative roots expect. Read-only on <sovereign>. Returns 1 on a copy that
# fails, naming it on stderr; call it as `rd_copy_project ... || <handler>` or bare under set -e.
rd_copy_project() {
  local sovereign=$1 dest=$2 svc
  mkdir -p "$dest/services" || return 1
  rsync -a --exclude=/.git --exclude=/Model --exclude=/World --exclude=/UI --exclude=/Effects \
    --exclude=/Audio "$sovereign/Resource/" "$dest/Resource/" || {
    echo "realdata: copying Resource failed" >&2
    return 1
  }
  rsync -a --exclude=/.git --exclude=/build --exclude=/External "$sovereign/Source/" "$dest/Source/" || {
    echo "realdata: copying Source failed" >&2
    return 1
  }
  for svc in "${SERVICES[@]}"; do
    mkdir -p "$dest/services/$svc" || return 1
    cp "$sovereign/services/$svc/go.mod" "$dest/services/$svc/" || return 1
    if [ -f "$sovereign/services/$svc/go.sum" ]; then cp "$sovereign/services/$svc/go.sum" "$dest/services/$svc/" || return 1; fi
  done
}

# rd_apply_patch <diff> <dir> <failure message>: applies the unified diff (a/ b/ prefixes) to <dir>;
# a diff that does not apply prints the message on stderr and ends the run with exit 2.
rd_apply_patch() {
  local diff
  diff=$(readlink -f "$1")
  if ! patch -p1 --forward --batch -d "$2" -i "$diff" > /dev/null 2>&1; then
    echo "$3" >&2
    exit 2
  fi
}
