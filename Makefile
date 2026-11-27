.PHONY: build test lint proto run-api run-gateway migrate docker-up docker-down web-dev web-build

# ─── Build ───────────────────────────────────────────────
build:
	go build -o bin/api      ./cmd/api
	go build -o bin/gateway  ./cmd/gateway
	go build -o bin/migrate  ./cmd/migrate
	go build -o bin/loadtest ./cmd/loadtest

# ─── Test ────────────────────────────────────────────────
test:
	go test -race -count=1 ./...

lint:
	golangci-lint run ./...

# ─── Protobuf ───────────────────────────────────────────
proto:
	cd internal/proto && buf generate

# ─── Run (dev) ───────────────────────────────────────────
run-api:
	go run ./cmd/api

run-gateway:
	go run ./cmd/gateway

migrate:
	go run ./cmd/migrate

# ─── Docker ──────────────────────────────────────────────
docker-up:
	docker compose up -d

docker-down:
	docker compose down

# ─── Frontend ────────────────────────────────────────────
web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run build
