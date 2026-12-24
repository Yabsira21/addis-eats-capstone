.PHONY: fmt vet test race api audit docs shutdown build run verify

APP_NAME := addis-eats-api

fmt:
	gofmt -l -w .

vet:
	go vet ./...

test:
	go test -count=1 ./...

race:
	go test -race -count=1 ./...

api:
	npx --yes newman run postman/addis-eats.json -e postman/local.json --env-var "demo_password=$${SEED_USER_PASSWORD}"

audit:
	bash ./scripts/audit.sh

docs:
	swag init -g cmd/api/main.go -o docs

shutdown:
	bash ./scripts/shutdown_probe.sh

build:
	go build -o bin/$(APP_NAME) ./cmd/api

run:
	go run ./cmd/api

verify:
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed on:"; gofmt -l .; exit 1)
	go vet ./...
	go test -count=1 ./...
	go test -race -count=1 ./...
	$(MAKE) audit
	go build ./...
