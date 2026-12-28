.DEFAULT_GOAL := check
GO ?= go
SERVICES := $(foreach d,$(patsubst %/.hz,%,$(wildcard */.hz)),$(if $(wildcard idl/$(d)/*.proto),$(d)))
MODULES := ./harness ./internal ./internal/hertz_gen ./crawler-cli $(addprefix ./,$(SERVICES))
PACKAGES := $(addsuffix /...,$(MODULES))
ifneq ($(filter $(SERVICES),$(MAKECMDGOALS)),)
SERVICE := $(filter $(SERVICES),$(MAKECMDGOALS))
.PHONY: $(SERVICE)
$(SERVICE): ;
endif

include deploy/idl.mk

.PHONY: check test build fmt-check arch-check
check: fmt-check test build arch-check
fmt-check:
	@test -z "$$(gofmt -l $(MODULES))" || { gofmt -l $(MODULES); exit 1; }
test:
	$(GO) test $(PACKAGES)
build:
	$(GO) build $(PACKAGES)
arch-check:
	@set -e; for s in $(SERVICES); do (cd $$s && $(GO) run ../harness/tools/archcheck); done
