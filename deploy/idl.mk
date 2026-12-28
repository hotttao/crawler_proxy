HZ ?= hz
PROTOC ?= protoc
GO_PREFIX := media_harness
HERTZ_GEN := internal/hertz_gen
HERTZ_GEN_MODULE := $(GO_PREFIX)/$(HERTZ_GEN)
HERTZ_GEN_MODEL := $(HERTZ_GEN_MODULE)/model
# Use the shared Infra handler layout when supplied. No scaffold is vendored.
MEDIA_INFRA_DIR ?= $(abspath ../../github/media_infra)
HZ_TEMPLATES ?= $(wildcard $(MEDIA_INFRA_DIR)/internal/templates/server/hertz.yaml)
IDL_APPS := $(if $(SERVICE),$(filter $(SERVICES),$(SERVICE)),$(SERVICES))
PROTOS := $(foreach s,$(IDL_APPS),$(wildcard idl/$(s)/*.proto))

.PHONY: check-idl idl hz-gen hz-model hz-update hz-client swagger-gen pb-config generate generation-check
.NOTPARALLEL: generate hz-gen idl
check-idl:
	@test -n "$(PROTOS)" || { echo "请选择后端服务 $(SERVICES)"; exit 1; }
idl: hz-model hz-client
hz-gen: idl hz-update
generate: pb-config hz-gen swagger-gen

pb-config:
	$(PROTOC) -I idl --go_out=$(HERTZ_GEN) --go_opt=module=$(HERTZ_GEN_MODULE) config/config.proto
hz-model: check-idl
	@set -e; cd $(HERTZ_GEN); for p in $(PROTOS); do \
		$(HZ) model --module $(HERTZ_GEN_MODULE) --model_dir model --idl ../../$$p --proto_path ../../idl; \
	done
	gofmt -w $(HERTZ_GEN)/model
hz-client: check-idl
	@set -e; cd $(HERTZ_GEN); for p in $(PROTOS); do \
		grep -Eq '^[[:space:]]*service[[:space:]]' ../../$$p || continue; \
		s=$${p#idl/}; $(HZ) client --module $(HERTZ_GEN_MODULE) --idl ../../$$p --proto_path ../../idl \
			--force_client --client_dir $${s%%/*} --use $(HERTZ_GEN_MODEL); \
	done
hz-update: check-idl
	@set -e; for p in $(PROTOS); do \
		grep -Eq '^[[:space:]]*service[[:space:]]' $$p || continue; \
		s=$${p#idl/}; s=$${s%%/*}; (cd $$s && $(HZ) update --idl ../$$p --proto_path ../idl \
			--module $(GO_PREFIX)/$$s --use $(HERTZ_GEN_MODEL) --sort_router \
			$(if $(HZ_TEMPLATES),--customize_package "$(HZ_TEMPLATES)")); \
	done
swagger-gen: check-idl
	@set -e; for s in $(IDL_APPS); do \
		mkdir -p $$s/swagger; \
		$(PROTOC) -I idl --openapi_out=$$s/swagger --openapi_opt=naming=proto idl/$$s/*.proto; \
	done

generation-check: check-idl
	@set -e; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	paths="$(HERTZ_GEN) $(foreach s,$(IDL_APPS),$(s)/biz/router $(s)/biz/handler $(s)/router_gen.go $(s)/swagger)"; \
	for p in $$paths; do mkdir -p "$$tmp/$$(dirname $$p)"; cp -a "$$p" "$$tmp/$$p"; done; \
	$(MAKE) generate SERVICE=$(SERVICE); \
	for p in $$paths; do diff -qr "$$tmp/$$p" "$$p"; done
