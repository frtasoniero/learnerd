.PHONY: build test vet run seed

build:
	go build ./...

test:
	go test ./...

vet:
	go vet ./...

run:
	go run ./cmd/learnerd

seed:
	go run ./cmd/learnerd seed