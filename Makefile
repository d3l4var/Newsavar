PROJECT := news-platform

.PHONY: fmt test test-db build run check e2e

fmt:
	gofmt -w ./cmd ./internal ./tests

test:
	go test ./...

# Database-backed suites (tests/e2e, internal/automation) need a disposable DB.
test-db:
	@: "$${NEWS_PLATFORM_TEST_DATABASE_URL:?set NEWS_PLATFORM_TEST_DATABASE_URL}"
	go test -race -count=1 -p 1 ./...

build:
	mkdir -p bin
	go build -o bin/$(PROJECT) ./cmd/server

run:
	go run ./cmd/server

check: fmt test build

e2e: test-db
