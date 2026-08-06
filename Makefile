BINARY := learnerd
DIST_DIR := dist
BUILD_FLAGS := -trimpath
LDFLAGS := -s -w

.PHONY: \
	build build-all build-linux build-macos build-windows \
	clean test vet run seed release-check release-snapshot

build:
	go build $(BUILD_FLAGS) -o $(BINARY) ./cmd/learnerd

build-all: build-linux build-macos build-windows

build-linux:
	mkdir -p $(DIST_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
		go build $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" \
		-o $(DIST_DIR)/$(BINARY)-linux-amd64 ./cmd/learnerd

	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
		go build $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" \
		-o $(DIST_DIR)/$(BINARY)-linux-arm64 ./cmd/learnerd

build-macos:
	mkdir -p $(DIST_DIR)
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 \
		go build $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" \
		-o $(DIST_DIR)/$(BINARY)-darwin-amd64 ./cmd/learnerd

	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 \
		go build $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" \
		-o $(DIST_DIR)/$(BINARY)-darwin-arm64 ./cmd/learnerd

build-windows:
	mkdir -p $(DIST_DIR)
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
		go build $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" \
		-o $(DIST_DIR)/$(BINARY)-windows-amd64.exe ./cmd/learnerd

clean:
	rm -rf $(BINARY) $(DIST_DIR)

test:
	go test ./...

vet:
	go vet ./...

run:
	go run ./cmd/learnerd

seed:
	go run ./cmd/learnerd seed

release-check:
	goreleaser check

release-snapshot:
	goreleaser release --snapshot --clean