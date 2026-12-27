# 归档构建可显式传入 GIT_COMMIT；没有 Git 元数据时保留开发默认值。
GIT_COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

# 生成dto
.PHONY: dto
dto:
	goverter gen ./internal/biz/convert

# 生成代码
.PHONY: generate
generate:
	@set -eu; out=$$(mktemp -d ./buf-output.XXXXXX); \
	trap 'rm -r "$$out"' EXIT; \
	buf generate --output "$$out"; \
	gen=dep/protobuf/gen; \
	test -s "$$out/$$gen/capability.json" && test -s "$$out/$$gen/capability.sha256" || { echo 'missing capability artifacts' >&2; exit 1; }; \
	mkdir -p "$$gen"; cp -R "$$out/$$gen/." "$$gen/"
	$(MAKE) dto

# 初始化项目
.PHONY: init
init: generate
	wire ./cmd/server
	go mod tidy

# 运行项目
.PHONY: run
run:
	go run ./cmd/server

# 构建项目
.PHONY: build
build: init
	go build -ldflags="-s -w -X 'go-layout/internal/server.GitCommit=$(GIT_COMMIT)' -X 'go-layout/internal/server.BuildTime=$(BUILD_TIME)'" -o main ./cmd/server/

# 提交代码
.PHONY: push
push:
	git push gitee main
	git push github main

# 拉取代码
.PHONY: pull
pull:
	git pull --rebase gitee main

# 运行测试
.PHONY: test
test:
	go test -race -count=1 ./...
	go vet ./...
