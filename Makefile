-include .env
export

DB_URL=postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=disable

.PHONY: up down run seed sim test test-race vet migrate-up migrate-down psql

up:
	docker compose up -d

down:
	docker compose down

run:
	go run ./cmd/api

seed:
	go run ./cmd/seed

sim:
	go run ./cmd/simulator --url ws://localhost:$(or $(OCPP_PORT),8887) --ids DEL-CP-001,DEL-CP-002 --speed 20

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

migrate-up:
	migrate -path migrations -database "$(DB_URL)" up

migrate-down:
	migrate -path migrations -database "$(DB_URL)" down 1

psql:
	docker compose exec db psql -U $(DB_USER) -d $(DB_NAME)
