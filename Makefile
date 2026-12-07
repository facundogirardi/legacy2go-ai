.PHONY: test lint build run docker

test:
	go test -race -cover ./...

lint:
	gofmt -l . && go vet ./...

build:
	go build -o bin/legacy2go ./cmd/legacy2go

run:
	go run ./cmd/legacy2go serve

docker:
	docker build -t legacy2go .
