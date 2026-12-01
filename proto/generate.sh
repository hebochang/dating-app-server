#!/usr/bin/env bash
set -euo pipefail

project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$project_root"

protoc_bin="${PROTOC:-$project_root/.tools/protoc/bin/protoc}"
go_bin="${GO_BIN:-$project_root/.tools/go/bin/go}"
plugin_bin="$project_root/.tools/bin"

if [[ ! -x "$protoc_bin" ]]; then
  echo "Set PROTOC to an installed Protocol Buffers compiler (pinned version 33.0)." >&2
  exit 1
fi
if [[ ! -x "$go_bin" ]]; then
  go_bin="$(command -v go)"
fi

mkdir -p "$plugin_bin"
GOBIN="$plugin_bin" "$go_bin" install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
GOBIN="$plugin_bin" "$go_bin" install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2

proto_files=(proto/dating/*/v1/*.proto)

PATH="$plugin_bin:$PATH" "$protoc_bin" \
  --proto_path=proto \
  --proto_path="$(dirname "$(dirname "$protoc_bin")")/include" \
  --go_out=. --go_opt=module=github.com/99xiangqin/dating-app-server \
  --go-grpc_out=. --go-grpc_opt=module=github.com/99xiangqin/dating-app-server \
  "${proto_files[@]}"

"$go_bin" run ./api/specgen
