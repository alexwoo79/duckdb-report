GO ?= go
WAILS_VERSION ?= v2.13.0
WAILS ?= $(GO) run github.com/wailsapp/wails/v2/cmd/wails@$(WAILS_VERSION)
NPM ?= npm
UNAME_S := $(shell uname -s)
LINUX_WEBKIT_TAGS ?= webkit2_41
GO_TOOLCHAIN ?= go1.26.0
VERSION_PACKAGE := github.com/alexwoo79/duckdb-report/internal/version
BUILD_CHANNEL ?= dev
ifeq ($(origin BUILD_TIME), undefined)
BUILD_TIME := $(shell date '+%Y%m%d-%H%M%S')
endif
VERSION_LDFLAGS := -X $(VERSION_PACKAGE).Channel=$(BUILD_CHANNEL) -X $(VERSION_PACKAGE).BuildTime=$(BUILD_TIME)
BUILD_LDFLAGS ?= -s -w $(VERSION_LDFLAGS)
WINDOWS_CC ?= x86_64-w64-mingw32-gcc
WINDOWS_CXX ?= x86_64-w64-mingw32-g++
export GOTOOLCHAIN := $(GO_TOOLCHAIN)
CLI_NAME := duckdb-report-cli
ifeq ($(OS),Windows_NT)
CLI_NAME := duckdb-report-cli.exe
endif

WINDOWS_CGO_ENV := CGO_ENABLED=1
ifneq ($(filter $(UNAME_S),Darwin Linux),)
WINDOWS_CGO_ENV += CC=$(WINDOWS_CC) CXX=$(WINDOWS_CXX)
endif

GO_TEST_TAGS :=
ifeq ($(UNAME_S),Linux)
GO_TEST_TAGS := $(LINUX_WEBKIT_TAGS)
endif
COVERAGE_MIN ?= 65

.PHONY: all test coverage frontend build build-cli build-linux build-windows build-windows-cli dev run

all: test build build-cli

test:
ifeq ($(GO_TEST_TAGS),)
	go test ./...
else
	go test -tags "$(GO_TEST_TAGS)" ./...
endif
	cd frontend && $(NPM) run build

coverage:
ifeq ($(GO_TEST_TAGS),)
	go test -race -shuffle=on -covermode=atomic -coverprofile=coverage.out ./...
else
	go test -race -shuffle=on -covermode=atomic -coverprofile=coverage.out -tags "$(GO_TEST_TAGS)" ./...
endif
	bash scripts/check-coverage.sh coverage.out $(COVERAGE_MIN)

frontend:
	cd frontend && $(NPM) ci

build:
ifeq ($(UNAME_S),Darwin)
	CGO_LDFLAGS="$${CGO_LDFLAGS:--mmacosx-version-min=13.0}" $(WAILS) build -trimpath -ldflags="$(BUILD_LDFLAGS)"
else ifeq ($(UNAME_S),Linux)
	$(WAILS) build -trimpath -ldflags="$(BUILD_LDFLAGS)" -tags "$(LINUX_WEBKIT_TAGS)"
else
	$(WAILS) build -trimpath -ldflags="$(BUILD_LDFLAGS)"
endif

build-cli:
	go build -trimpath -ldflags="$(BUILD_LDFLAGS)" -o "build/bin/$(CLI_NAME)" ./cmd/duckdb-report-cli

build-linux:
	$(WAILS) build -platform linux/amd64 -trimpath -ldflags="$(BUILD_LDFLAGS)" -tags "$(LINUX_WEBKIT_TAGS)"

build-windows-cli:
	GOOS=windows GOARCH=amd64 $(WINDOWS_CGO_ENV) go build -trimpath -ldflags="$(BUILD_LDFLAGS)" -o "build/bin/duckdb-report-cli.exe" ./cmd/duckdb-report-cli

build-windows: build-windows-cli
	$(WINDOWS_CGO_ENV) $(WAILS) build -platform windows/amd64 -nsis -installscope user -webview2 download -trimpath -ldflags="$(BUILD_LDFLAGS)"

dev:
ifeq ($(UNAME_S),Linux)
	$(WAILS) dev -ldflags="$(VERSION_LDFLAGS)" -tags "$(LINUX_WEBKIT_TAGS)"
else
	$(WAILS) dev -ldflags="$(VERSION_LDFLAGS)"
endif

run: build
ifeq ($(UNAME_S),Darwin)
	open build/bin/duckdb_report.app
else
	./build/bin/duckdb_report
endif
