SHELL := /bin/bash

BINARY := hyper2000-monitor
CMD_DIR := ./cmd/hyper2000-monitor
BIN_DIR := ./bin
IMAGE := hyper2000-monitor:latest

.PHONY: all build test fmt tidy clean docker-build docker-bake docker-compose run openwrt-build install

all: build

build: ## Build the Go binary
	mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build -o $(BIN_DIR)/$(BINARY) $(CMD_DIR)

run: build ## Run the binary with current environment
	$(BIN_DIR)/$(BINARY)

test: ## Run unit tests
	go test ./...

fmt: ## Format Go sources
	gofmt -w ./cmd ./internal

tidy: ## Sync go.mod and go.sum
	go mod tidy

clean: ## Remove build artifacts
	rm -rf $(BIN_DIR)

docker-build: ## Build the container image using docker build
	docker build -t $(IMAGE) .

docker-bake: ## Build the container image using docker buildx bake
	docker buildx bake -f docker-bake.hcl

docker-compose: ## Run services with docker compose
	docker compose up --build

# Build for OpenWrt (MIPS little-endian, static)
openwrt-build: ## Build the Go binary for OpenWrt (ramips/mt7620, mipsle)
	mkdir -p $(BIN_DIR)
	GOOS=linux GOARCH=mipsle GOMIPS=softfloat CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BIN_DIR)/$(BINARY)-openwrt $(CMD_DIR)

install: openwrt-build ## Build for OpenWrt and copy to device
	scp $(BIN_DIR)/$(BINARY)-openwrt \
		$${OPENWRT_USER:-root}@$${OPENWRT_HOST:-192.168.1.1}:$${OPENWRT_PATH:-/usr/bin/$(BINARY)}
