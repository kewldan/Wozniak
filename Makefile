.PHONY: build test e2e generate generate-api generate-db api-lint web-dev up down

build:
	go build -o bin/ ./cmd/...

test:
	go test ./...

e2e:
	scripts/e2e.sh

generate: generate-api generate-db

generate-api:
	go tool oapi-codegen -config api/oapi-codegen.yaml api/openapi.yaml
	go tool oapi-codegen -config api/agent-oapi-codegen.yaml api/agent.yaml

generate-db:
	go tool sqlc generate

api-lint:
	bunx @redocly/cli@2.82.0 lint api/openapi.yaml api/agent.yaml

web-dev:
	cd web && bun run dev

up:
	docker compose up -d --build

down:
	docker compose down
