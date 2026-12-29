SHELL := /bin/bash
.PHONY: help demo tools test check check-reports core app preview smoke

help:
	@printf '%s\n' 'make demo           仅用虚构文件演示目录识别' \
	  'make tools          构建 build/compat' \
	  'make test           检查目录匹配、实测和报告规则' \
	  'make check          运行完整 Mac 源码检查' \
	  'make app            构建并验证本机 Mac 应用与工具' \
	  'make smoke          构建后验证探测器和独立副本' \
	  'make preview        用虚构资料渲染启动器界面' \
	  'make check-reports  校验整个兼容性报告目录'

tools:
	@mkdir -p build
	go build -trimpath -ldflags "-X main.revision=$$(bash scripts/revision.sh)" -o build/compat ./cmd/compat

demo: tools
	@./build/compat demo

test:
	go test -count=1 ./cmd/compat ./internal/...

check-reports:
	go run ./cmd/compat check

check: check-reports
	@test -z "$$(gofmt -l assets cmd internal)" || { gofmt -l assets cmd internal; exit 1; }
	go mod verify
	go vet ./...
	go test -count=1 ./...
	@for script in scripts/build.sh scripts/fetch-core.sh scripts/host.sh scripts/revision.sh scripts/smoke.sh; do bash -n "$$script" || exit 1; done
	@mkdir -p build
	bash scripts/host.sh -o build/KomorebiPlayer

core:
	@if [[ -z "$$CORE_DIR" && ! -f build/deps/core17/libshinki_emu_art3m1s_core.dylib ]]; then bash scripts/fetch-core.sh; fi

app: tools core
	bash scripts/build.sh

smoke: app
	bash scripts/smoke.sh

preview:
	KOMOREBI_PREVIEW=1 go test -count=1 -run '^TestPreview$$' ./cmd/komorebi
