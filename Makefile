.PHONY: run migrate test docker-up

run:
	go run .

migrate:
	psql "$$POSTGRES_DSN" -f migrations/001_init.sql && \
	psql "$$POSTGRES_DSN" -f migrations/002_indexes.sql

test:
	go test ./...

docker-up:
	docker compose up --build


