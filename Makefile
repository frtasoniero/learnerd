BINARY := learnerd
DIST_DIR := dist
VERSION ?= dev
BUILD_FLAGS := -trimpath
LDFLAGS := -s -w -X main.Version=$(VERSION)
COVERAGE_FILE := coverage.out
COVERAGE_MIN := 80

.PHONY: \
	build build-all build-linux build-macos build-windows \
	clean fmt fmt-check test coverage coverage-check lint vet vulncheck verify \
	run seed release-check release-snapshot

build:
	go build $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" -o $(BINARY) ./cmd/learnerd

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
	rm -rf $(BINARY) $(DIST_DIR) $(COVERAGE_FILE)

fmt:
	gofmt -w $$(find . -name '*.go' -type f -not -path './.git/*')

fmt-check:
	@unformatted="$$(gofmt -l $$(find . -name '*.go' -type f -not -path './.git/*'))"; \
	if [ -n "$$unformatted" ]; then \
		printf '%s\n' "The following files need formatting:" >&2; \
		printf '%s\n' "$$unformatted" >&2; \
		exit 1; \
	fi

test:
	go test -race -shuffle=on ./...

coverage:
	go test -race -shuffle=on -coverprofile=$(COVERAGE_FILE) ./...

coverage-check: coverage
	@total="$$(go tool cover -func=$(COVERAGE_FILE) | awk '/^total:/ { sub(/%$$/, "", $$3); print $$3 }')"; \
	if awk "BEGIN { exit !($$total >= $(COVERAGE_MIN)) }"; then \
		printf 'Total coverage %s%% meets the %s%% minimum.\n' "$$total" "$(COVERAGE_MIN)"; \
	else \
		printf 'Total coverage %s%% is below the %s%% minimum.\n' "$$total" "$(COVERAGE_MIN)" >&2; \
		exit 1; \
	fi

lint:
	golangci-lint run ./...

vet:
	go vet ./...

vulncheck:
	govulncheck ./...

verify: fmt-check coverage-check lint vet vulncheck build

run:
	go run ./cmd/learnerd

seed:
	go run ./cmd/learnerd seed

release-check:
	goreleaser check

release-snapshot:
	goreleaser release --snapshot --clean