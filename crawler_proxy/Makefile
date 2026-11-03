GO ?= go
.PHONY: run test check hz-update swagger-gen
run:
	$(GO) run .
test:
	$(GO) test ./...
check: test
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	$(GO) run ../harness/tools/archcheck/main.go
hz-update:
	$(MAKE) -C .. hz-update SERVICE=$(notdir $(CURDIR))
swagger-gen:
	$(MAKE) -C .. swagger-gen SERVICE=$(notdir $(CURDIR))
