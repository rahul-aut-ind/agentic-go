# A dependable support agent in Go

[![CodeQL](https://github.com/rahul-aut-ind/agentic-go/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/rahul-aut-ind/agentic-go/actions/workflows/github-code-scanning/codeql)

This repository shows how to build an AI agent that could run in production: what can go wrong, which guards prevent it, and how to prove that they work. The example is a customer support agent for an invented online shop, built with [Genkit for Go](https://genkit.dev/docs/get-started/?lang=go). All customers, orders and policies are invented.


### [Flow Diagram](https://rahul-aut-ind.github.io/agentic-go/)

| What can go wrong | What this agent does | Where |
|---|---|---|
| The model invents an answer | Answers only from policy PDFs and order data, and checks every model answer before it is shown | `internal/domain/guardrail`, `internal/app/supportagent` |
| A customer manipulates the agent | Pattern rules and a decision model stop the message | `internal/domain/guardrail` |
| A customer sees someone else's data | The model never sees or chooses a customer ID. The server adds it | `internal/app/supportagent/tools.go` |
| The model gives money away | It can only prepare a refund. The customer confirms, and staff approve large ones | `internal/app/shop` |
| The model provider is slow or down | Gemini, then Cloudflare Workers AI, then a local model if switched on, then a polite message | `internal/adapter/llm` |
| One customer floods the agent | Limits for requests per minute and tokens per day | `internal/app/supportagent/chat.go` |
| Simple questions cost time and money | Fixed rules and a cache answer them without a model | `internal/domain/messagerouting`, `internal/domain/answercache` |
| Nobody knows why it answered that way | Every step of every answer is a trace in MLflow | `internal/platform/telemetry` |
| A change makes it worse | 50 test conversations with quality targets | `tools/evaluate-agent` |
| It breaks at night | A monitor with alerts | `cmd/support-agent-monitor` |

All decisions, measurements and limits are in the [handbook](docs/support-agent-handbook.md).

## Start

You need Go, Docker, a Gemini API key and a Cloudflare account with a Workers AI token. [Ollama](https://ollama.com) is optional.

```
cp .env.example .env
make start-infrastructure
make reset-demo-data
make index-knowledge-documents
make run-support-agent
```

- Chat: http://localhost:8080
- Support team page: http://localhost:8080/support
- MLflow: http://localhost:5001

## Settings

All settings are in `.env`. There are no defaults in the code: if one is missing, the program stops and names it. `.env.example` lists all of them.

- `CLOUDFLARE_ACCOUNT_ID` and `CLOUDFLARE_AUTH_TOKEN` are for the fallback models and the judge. The three `FALLBACK_*_MODEL` settings may be empty. Without Cloudflare, `EVALUATION_JUDGE_MODEL` must be an Ollama model.
- `OLLAMA_BACKUP_ENABLED=true` adds the local `BACKUP_MODEL` after the cloud models. Get it first with `ollama pull`. The one in `.env.example` needs about 25 GB of memory. With `false`, Ollama is never called.
- `EVALUATION_JUDGE_MODEL` only grades answers. A name starting with `@cf/` runs at Cloudflare, any other name in Ollama.

Limits for quality and alerts are in `configs/`.

## Commands

| Command | Does |
|---|---|
| `make start-infrastructure`, `make stop-infrastructure` | Starts and stops Postgres and MLflow |
| `make delete-all-local-data` | Deletes both databases and all MLflow traces and evaluation runs |
| `make reset-demo-data` | Deletes all conversations and refunds, and restores the demo customers and orders |
| `make index-knowledge-documents` | Reads the PDFs in `knowledge-base/` and makes them searchable |
| `make run-support-agent` | Starts the agent |
| `make run-support-agent-monitor` | Watches the agent, page on http://localhost:8090 |
| `make evaluate-agent`, `make evaluate-agent-quick` | Resets the demo data, holds the test conversations and grades the answers |
| `make label-answers`, `make check-judge` | Checks whether the grading itself can be trusted |
| `make check-guardrails`, `check-message-routing`, `check-answer-cache`, `check-decision-models` | Checks one part of the agent |
| `make compare-knowledge-search` | Compares ways of searching the PDFs |
| `make load-test-agent` | Many customers at once, without using model quota |
| `make lint-and-test` | Checks the code |

## Structure

```
cmd/                          programs that run in production
  support-agent/                answers customers, chat page and staff page
  support-agent-monitor/        measures the running agent and raises alerts
  index-knowledge-documents/    turns the PDFs into searchable passages
tools/                        programs only developers run
  evaluate-agent/               test conversations and checks
  load-test-agent/              many customers at once
  reset-demo-data/              demo customers and orders
internal/
  domain/                     types and rules, no outside dependency
  app/                        what the system does, step by step
  adapter/                    one package per outside system
  platform/                   technical helpers, useful in any project
configs/                      quality targets and alert rules
knowledge-base/               the policy PDFs
evaluation/                   test cases and results
deploy/                       containers
docs/                         the handbook
archive/                      older Genkit experiments, a separate module
```

`domain` imports nothing from the other folders. `app` imports `domain` and `platform`, and describes what it needs as interfaces. `adapter` fulfils them. The handbook explains [where a new file goes](docs/support-agent-handbook.md#folders-what-belongs-where-and-why).
