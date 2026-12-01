GO := ./scripts/go
GOFLAGS ?= -p=2 -trimpath
CGO_ENABLED ?= 0
export GOFLAGS CGO_ENABLED

.PHONY: build dev smoke verify verify-tls token test check generate
build:
	@mkdir -p bin
	$(GO) build -o bin/server ./cmd/server

dev: build
	python3 scripts/local.py dev

smoke:
	python3 scripts/local.py smoke

verify: build
	python3 scripts/local.py verify

verify-tls: build
	python3 scripts/verify-tls.py

token:
	@python3 scripts/local.py token

test:
	$(GO) test ./...

check:
	$(GO) vet ./...

generate:
	GO_BIN="$(CURDIR)/scripts/go" ./proto/generate.sh
