run-local:
	go run cmd/service-genkit/main.go	

local-run: run-local

sanitize: lint test

lint:
	golangci-lint run --timeout=2m

test:
	go test ./... -v

run-agent:
	go run ./cmd/support-agent

ingest:
	go run ./cmd/ingest

seed:
	go run ./cmd/seed

monitor:
	go run ./cmd/monitor

load-test:
	go run ./cmd/loadtest

eval:
	go run ./cmd/evals run

eval-quick:
	go run ./cmd/evals run -quick

eval-label:
	go run ./cmd/evals label

eval-judge:
	go run ./cmd/evals judge

eval-guardrails:
	go run ./cmd/evals guardrails

eval-decisions:
	go run ./cmd/evals decisions

eval-routing:
	go run ./cmd/evals routing

eval-cache:
	go run ./cmd/evals cache

eval-retrieval:
	go run ./cmd/evals retrieval

up:
	docker compose --env-file .env -f deploy/docker-compose.yml up -d --wait

down:
	docker compose --env-file .env -f deploy/docker-compose.yml down
