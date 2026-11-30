.PHONY: up down build test-backend test-frontend lint-frontend loadtest

up:
	docker compose up --build

down:
	docker compose down -v

build:
	cd backend && go build ./...
	cd frontend && npm run build

test-backend:
	cd backend && go test -v ./...

test-backend-race:
	cd backend && go test -race -v ./...

test-frontend:
	cd frontend && npm run typecheck && npm run test

lint-frontend:
	cd frontend && npm run lint

loadtest:
	k6 run scripts/loadtest.js
