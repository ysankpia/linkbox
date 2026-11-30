.PHONY: run build test fmt vet check smoke

run:
	go run ./cmd/linkbox

build:
	go build -o linkbox ./cmd/linkbox

test:
	go test -race ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

check:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt needed on:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi
	@go vet ./...
	@go test -race ./...
	@go build ./...

smoke:
	./scripts/smoke.sh
