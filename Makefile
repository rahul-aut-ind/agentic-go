.PHONY: lint test lint-and-test \
	start-infrastructure stop-infrastructure delete-all-local-data reset-demo-data index-knowledge-documents \
	run-support-agent run-support-agent-monitor load-test-agent \
	evaluate-agent evaluate-agent-quick label-answers compare-knowledge-search \
	check-judge check-guardrails check-decision-models check-message-routing check-answer-cache

COMPOSE = docker compose --env-file .env -f deploy/docker-compose.yml

lint:
	golangci-lint run --timeout=2m

test:
	go test ./... -v

lint-and-test: lint test

start-infrastructure:
	$(COMPOSE) up -d --wait

stop-infrastructure:
	$(COMPOSE) down

delete-all-local-data:
	$(COMPOSE) down --volumes

reset-demo-data:
	go run ./tools/reset-demo-data

index-knowledge-documents:
	go run ./cmd/index-knowledge-documents

run-support-agent:
	go run ./cmd/support-agent

run-support-agent-monitor:
	go run ./cmd/support-agent-monitor

load-test-agent:
	go run ./tools/load-test-agent

evaluate-agent:
	go run ./tools/evaluate-agent run

evaluate-agent-quick:
	go run ./tools/evaluate-agent run -quick

label-answers check-judge check-guardrails check-decision-models check-message-routing check-answer-cache compare-knowledge-search:
	go run ./tools/evaluate-agent $@
