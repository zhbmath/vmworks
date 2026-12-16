# vmworks 构建脚本
#
# 常用目标：
#   make build    交叉编译 linux 节点代理 -> 压缩 -> 打包进服务端单文件
#   make test     运行单元与集成测试
#   make dist     发布用：为各平台生成服务端与 agent 二进制
#   make clean    清理产物

SHELL := /bin/sh

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

BIN := bin
DIST := dist
AGENT_DIR := $(BIN)/agents
ASSETS := internal/assets/agents
AGENT_PLATFORMS := linux/amd64 linux/arm64
DIST_PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

.PHONY: all build server agents test vet fmt clean dist help

all: build

help:
	@sed -n '2,10p' Makefile

## 构建服务端（内置 UI 与 linux 节点代理）
build: agents
	@mkdir -p $(BIN)
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN)/vmworks ./cmd/vmworks
	@ls -lh $(BIN)/vmworks

## 仅构建服务端（不重新生成内置代理）
server:
	@mkdir -p $(BIN)
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN)/vmworks ./cmd/vmworks

## 交叉编译节点代理并 gzip 压缩到 internal/assets/agents
agents:
	@mkdir -p $(AGENT_DIR) $(ASSETS)
	@for t in $(AGENT_PLATFORMS); do \
		os=$${t%/*}; arch=$${t#*/}; \
		echo "==> agent $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" \
			-o $(AGENT_DIR)/vmworks-agent-$$os-$$arch ./cmd/vmworks-agent || exit 1; \
		gzip -9 -c $(AGENT_DIR)/vmworks-agent-$$os-$$arch > $(ASSETS)/vmworks-agent-$$os-$$arch.gz || exit 1; \
	done
	@ls -lh $(ASSETS)/*.gz

## 本机平台的 agent（开发调试）
agent:
	@mkdir -p $(BIN)
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN)/vmworks-agent ./cmd/vmworks-agent

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w $$(find . -name '*.go' -not -path './dist/*')

## 发布：各平台服务端与 agent
dist: agents
	@mkdir -p $(DIST)
	@for t in $(DIST_PLATFORMS); do \
		os=$${t%/*}; arch=$${t#*/}; ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		echo "==> vmworks $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" \
			-o $(DIST)/vmworks-$$os-$$arch$$ext ./cmd/vmworks || exit 1; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" \
			-o $(DIST)/vmworks-agent-$$os-$$arch$$ext ./cmd/vmworks-agent || exit 1; \
	done
	@cp scripts/install.sh $(DIST)/install.sh
	@ls -lh $(DIST)

clean:
	rm -rf $(BIN) $(DIST)
	rm -f $(ASSETS)/*.gz
