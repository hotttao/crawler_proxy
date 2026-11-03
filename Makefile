GO ?= go
HZ ?= hz
PROTOC ?= protoc
SERVICE ?= crawler_proxy
PROTOS := $(wildcard idl/$(SERVICE)/*.proto)
MODULES := $(shell $(GO) list -m -f '{{if .Main}}{{.Dir}}{{end}}' | grep -v '/harness$$')

.PHONY: check test build arch-check fmt-check generate pb-config hz-model hz-update hz-client swagger-gen generation-check
check: fmt-check test build arch-check

fmt-check:
	@test -z "$$(gofmt -l $(MODULES))" || { gofmt -l $(MODULES); exit 1; }
	$(MAKE) -C harness fmt-check

test:
	$(MAKE) -C harness test
	@for m in $(MODULES); do $(GO) -C $$m test ./... || exit 1; done

build:
	$(MAKE) -C harness build
	@for m in $(MODULES); do $(GO) -C $$m build ./... || exit 1; done

arch-check:
	@for m in $(MODULES); do if test -d "$$m/biz"; then (cd "$$m" && $(GO) run $(CURDIR)/harness/tools/archcheck/main.go) || exit 1; fi; done

pb-config:
	$(PROTOC) -I idl --go_out=hertz_gen --go_opt=module=media_harness/hertz_gen idl/config/config.proto

hz-model:
	@for p in $(PROTOS); do (cd hertz_gen && $(HZ) model --module media_harness/hertz_gen --model_dir model --idl ../$$p --proto_path ../idl) || exit 1; done
	gofmt -w hertz_gen/model

hz-update:
	@for p in $(PROTOS); do (cd $(SERVICE) && $(HZ) update --idl ../$$p --proto_path ../idl --module media_harness/$(SERVICE) --use media_harness/hertz_gen/model --sort_router) || exit 1; done

hz-client:
	@for p in $(PROTOS); do (cd hertz_gen && $(HZ) client --module media_harness/hertz_gen --idl ../$$p --proto_path ../idl --force_client --client_dir $(SERVICE) --use media_harness/hertz_gen/model) || exit 1; done

swagger-gen:
	mkdir -p $(SERVICE)/swagger
	$(PROTOC) -I idl --openapi_out=$(SERVICE)/swagger --openapi_opt=naming=proto $(PROTOS)

generate:
	$(MAKE) pb-config
	$(MAKE) hz-model
	$(MAKE) hz-update
	$(MAKE) hz-client
	$(MAKE) swagger-gen

generation-check:
	@tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	for p in hertz_gen $(SERVICE)/biz/router $(SERVICE)/router_gen.go $(SERVICE)/swagger; do \
	  mkdir -p "$$tmp/$$(dirname "$$p")"; cp -a "$$p" "$$tmp/$$p"; \
	done; \
	$(MAKE) generate SERVICE=$(SERVICE) || exit 1; \
	for p in hertz_gen $(SERVICE)/biz/router $(SERVICE)/router_gen.go $(SERVICE)/swagger; do \
	  diff -r "$$tmp/$$p" "$$p" || exit 1; \
	done
