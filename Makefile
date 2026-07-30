.PHONY: build test test-race test-coverage clean lint smoke run install

APP_NAME = solver-wordle

build:
	go build -ldflags="-s -w" -o bin/$(APP_NAME) .

test:
	go test ./... -v -cover -coverprofile=coverage.out

test-race:
	go test ./... -race -v

test-coverage-threshold:
	@go test ./... -coverprofile=coverage.out > /dev/null 2>&1; \
	COVERAGE=$$(go tool cover -func=coverage.out | grep total | awk '{print $$3}' | sed 's/%//'); \
	echo "Total coverage: $$COVERAGE%"; \
	if [ "$$(echo "$$COVERAGE < 80" | bc)" = "1" ]; then \
		echo "Coverage $$COVERAGE% is below 80% threshold"; \
		exit 1; \
	else \
		echo "Coverage threshold met"; \
	fi

clean:
	rm -rf bin/ coverage.out

lint:
	go vet ./...

smoke: build
	./bin/$(APP_NAME) --help

run: build
	./bin/$(APP_NAME)

install:
	go install .
