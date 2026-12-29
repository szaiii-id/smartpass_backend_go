.PHONY: db-up db-down db-reset api build seed test vet fmt smoke tidy

db-up:
	docker compose up -d

db-down:
	docker compose down

db-reset:
	docker compose down -v
	docker compose up -d

api:
	go run ./cmd/api

# Hardened release binary: no paths, symbols or build ID to mine.
build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -buildid=" -o bin/api ./cmd/api

seed:
	go run ./cmd/seed

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

smoke:
	./scripts/smoke_test.sh

tidy:
	go mod tidy
