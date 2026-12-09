-include .env
export

DB_URL=postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=disable
TEST_DB_URL=postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/evtest?sslmode=disable
SIM_SPEED ?= 20

.PHONY: up down run worker seed sim test test-race test-integration vet fmt migrate-up migrate-down psql postman openapi-lint docker-build docker-up docker-down

up:
	docker compose up -d

down:
	docker compose down

run:
	go run ./cmd/api

worker:
	go run ./cmd/worker

seed:
	go run ./cmd/seed

sim:
	go run ./cmd/simulator --url ws://localhost:$(or $(OCPP_PORT),8887) --ids DEL-CP-001,DEL-CP-002 --speed $(SIM_SPEED)

postman:
	npx --yes newman run "postman/EV Charging Backend.postman_collection.json" -e "postman/EV Charging Local.postman_environment.json"

test:
	go test ./...

test-race:
	go test -race ./...

test-integration:
	docker compose exec -T db psql -U $(DB_USER) -d postgres -c "DROP DATABASE IF EXISTS evtest"
	docker compose exec -T db psql -U $(DB_USER) -d postgres -c "CREATE DATABASE evtest"
	migrate -path migrations -database "$(TEST_DB_URL)" up
	TEST_DATABASE_URL="$(TEST_DB_URL)" go test -race -tags integration -p 1 ./...

vet:
	go vet ./...

openapi-lint:
	npx --yes @redocly/cli lint api/openapi.yaml

fmt:
	gofmt -w ./cmd ./internal

migrate-up:
	migrate -path migrations -database "$(DB_URL)" up

migrate-down:
	migrate -path migrations -database "$(DB_URL)" down 1

psql:
	docker compose exec db psql -U $(DB_USER) -d $(DB_NAME)

docker-build:
	docker build -f deployments/docker/Dockerfile -t ev-charging-backend:local .

docker-up:
	docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build

docker-down:
	docker compose -f docker-compose.yml -f docker-compose.prod.yml down
