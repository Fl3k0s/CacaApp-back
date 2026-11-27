.PHONY: run build test docker-up docker-down migrate-up migrate-down tidy

run:
	go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

test:
	go test -v -race ./...

docker-up:
	docker compose up --build -d

docker-down:
	docker compose down -v

migrate-up:
	go run ./cmd/api -migrate-only

tidy:
	go mod tidy
