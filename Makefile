.PHONY: up down test test-integration

up:
	docker compose --env-file config.env up --build

down:
	docker compose --env-file config.env down -v

test:
	go test ./...

test-integration:
	TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/wallet?sslmode=disable \
	go test -tags=integration ./...