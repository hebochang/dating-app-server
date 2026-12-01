#!/usr/bin/env bash
# Build once using the project SDK and module cache on the host.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
case "$(docker info --format '{{.Architecture}}')" in
  arm64|aarch64) arch=arm64 ;;
  amd64|x86_64) arch=amd64 ;;
  *) echo 'Unsupported Docker CPU architecture' >&2; exit 1 ;;
esac
mkdir -p work/docker
for ca in /etc/ssl/certs/ca-certificates.crt /etc/ssl/cert.pem /etc/pki/tls/certs/ca-bundle.crt; do
  if [[ -s "$ca" ]]; then cp "$ca" work/docker/ca-certificates.crt; break; fi
done
test -s work/docker/ca-certificates.crt || { echo 'System CA bundle missing' >&2; exit 1; }
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" GOMAXPROCS=2 ./scripts/go build -p=2 -trimpath -ldflags='-s -w' -o work/docker/server ./cmd/server
docker build --provenance=false --platform "linux/$arch" -t dating-app-server:local -f deploy/local/Dockerfile.runtime work/docker
mkdir -p work/kafka-init
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" GOMAXPROCS=2 ./scripts/go build -p=2 -trimpath -ldflags='-s -w' -o work/kafka-init/kafka-init ./cmd/kafka-init
docker build --provenance=false --platform "linux/$arch" -t dating-kafka-init:local -f deploy/local/kafka/Dockerfile.runtime work/kafka-init
