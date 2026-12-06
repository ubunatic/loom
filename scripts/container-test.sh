#!/usr/bin/env bash
set -euo pipefail

out_dir="${CONTAINER_OUT:-/out}"
mkdir -p "${out_dir}/go-cache" "${out_dir}/bin" "${out_dir}/home"
export GOCACHE="${out_dir}/go-cache"
export GOWORK=off

run_check() {
   local name="$1"
   shift
   printf '\n==> %s\n' "$name"
   "$@" 2>&1 | tee "${out_dir}/${name}.log"
}

measure_install() {
   local start_ns end_ns elapsed_ms gopath
   gopath=$(go env GOPATH)
   start_ns=$(date +%s%N)
   GOPATH="$gopath" HOME="${out_dir}/home" GOBIN="${out_dir}/bin" make install
   end_ns=$(date +%s%N)
   elapsed_ms=$(( (end_ns - start_ns) / 1000000 ))
   printf 'install duration: %d ms\n' "$elapsed_ms"
   ls -lh "${out_dir}/bin"
   du -sh "${out_dir}/bin"
}

run_check lint make lint
run_check spec make validate-spec
run_check geometry make geometry-replay
run_check build go build ./...
run_check install measure_install
run_check test go test -race ./...
