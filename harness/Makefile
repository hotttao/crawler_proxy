# Only repository-independent tools are part of this workspace's harness checks.
GO ?= go
PACKAGES := ./tools/archcheck ./tools/deadcheck ./tools/gormgen

.PHONY: check test build fmt-check
check: fmt-check test build

test:
	$(GO) test $(PACKAGES)

build:
	$(GO) build $(PACKAGES)

fmt-check:
	@test -z "$$(gofmt -l tools/archcheck tools/deadcheck tools/gormgen)" || { gofmt -l tools/archcheck tools/deadcheck tools/gormgen; exit 1; }
