SHELL := /bin/sh

GO ?= go
BINARY ?= guo
DIST ?= dist

BUILD_FLAGS ?= -trimpath
LDFLAGS ?= -s -w

SOURCES := $(wildcard *.go) $(wildcard web/*) go.mod go.sum
HOST := $(shell $(GO) env GOOS)-$(shell $(GO) env GOARCH)

.PHONY: all build run fmt vet tidy clean help \
	build-linux-amd64 build-linux-arm64 build-darwin-amd64 build-darwin-arm64

all: build-linux-amd64 build-linux-arm64 build-darwin-amd64 build-darwin-arm64

build: $(DIST)/$(BINARY)-$(HOST)

build-linux-amd64: $(DIST)/$(BINARY)-linux-amd64
build-linux-arm64: $(DIST)/$(BINARY)-linux-arm64
build-darwin-amd64: $(DIST)/$(BINARY)-darwin-amd64
build-darwin-arm64: $(DIST)/$(BINARY)-darwin-arm64

$(DIST)/$(BINARY)-linux-amd64: $(SOURCES)
	@mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(BUILD_FLAGS) -ldflags '$(LDFLAGS)' -o $@ .

$(DIST)/$(BINARY)-linux-arm64: $(SOURCES)
	@mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build $(BUILD_FLAGS) -ldflags '$(LDFLAGS)' -o $@ .

$(DIST)/$(BINARY)-darwin-amd64: $(SOURCES)
	@mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 $(GO) build $(BUILD_FLAGS) -ldflags '$(LDFLAGS)' -o $@ .

$(DIST)/$(BINARY)-darwin-arm64: $(SOURCES)
	@mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO) build $(BUILD_FLAGS) -ldflags '$(LDFLAGS)' -o $@ .

run:
	$(GO) run .

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

tidy:
	$(GO) mod tidy

clean:
	rm -rf $(DIST)

help:
	@printf '%s\n' \
		'Usage: make [target]' \
		'' \
		'Targets:' \
		'  all                 构建 linux/darwin × amd64/arm64（默认）' \
		'  build               仅构建当前平台' \
		'  build-linux-amd64   构建 linux/amd64' \
		'  build-linux-arm64   构建 linux/arm64' \
		'  build-darwin-amd64  构建 darwin/amd64' \
		'  build-darwin-arm64  构建 darwin/arm64' \
		'  run                 本地运行' \
		'  fmt                 格式化 Go 代码' \
		'  vet                 静态检查' \
		'  tidy                整理 go.mod/go.sum' \
		'  clean               删除 dist/' \
		'  help                显示本帮助'
