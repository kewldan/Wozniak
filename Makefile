.PHONY: build test e2e shell-lint shell-test generate generate-api generate-db api-lint web-dev docs-dev docs-screenshots up down

build:
	go build -o bin/ ./cmd/...

test:
	go test ./...

e2e:
	scripts/e2e.sh

shell-lint:
	shellcheck -x deploy/install.sh scripts/*.sh examples/jobs/*

shell-test:
	scripts/test_install.sh

generate: generate-api generate-db

generate-api:
	go tool oapi-codegen -config api/oapi-codegen.yaml api/openapi.yaml
	go tool oapi-codegen -config api/agent-oapi-codegen.yaml api/agent.yaml

generate-db:
	go tool sqlc generate

api-lint:
	bunx @redocly/cli@2.98.0 lint api/openapi.yaml api/agent.yaml

web-dev:
	cd web && bun run dev

up:
	docker compose up -d --build

down:
	docker compose down

docs-dev:
	cd site && bun install && bun run dev

docs-screenshots:
	cd web && bun install --frozen-lockfile
	cd site && bun install --frozen-lockfile && bun run screenshots
