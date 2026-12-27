.PHONY: up up-ai up-scale down logs test smoke

up:
	docker compose up --build -d

up-ai:
	docker compose --profile ai up --build -d

up-scale:
	docker compose --profile scale up --build -d

down:
	docker compose --profile ai --profile scale down

logs:
	docker compose logs -f

test:
	docker run --rm -v $(PWD)/services/api:/src -v $(PWD)/migrations:/src/migrations -w /src golang:1.24-alpine go test ./...
	docker run --rm -v $(PWD)/services/worker:/src -w /src python:3.11-slim sh -c "pip install -q pytest httpx pydantic pillow && python -m pytest -v"

smoke:
	./scripts/smoke_test.sh
