TEST_DATABASE_URL ?= postgres://wallet:wallet@localhost:5432/wallet?sslmode=disable

.PHONY: run test test-integration lint up down

run:
	go run ./cmd/server

test:
	go test ./... -race -cover

test-integration:
	docker compose up -d postgres
	TEST_DATABASE_URL=$(TEST_DATABASE_URL) go test ./... -race -cover -count=1

lint:
	gofmt -l . | (! grep .)
	go vet ./...

up:
	docker compose up --build

down:
	docker compose down -v
