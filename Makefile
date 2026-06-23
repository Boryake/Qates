.PHONY: build test clean install lint sync-assets release-check release-snapshot

BINARY=qates
BUILD_DIR=bin

build:
	go build -o $(BUILD_DIR)/$(BINARY) ./cmd/qates

test:
	go test ./...

clean:
	rm -rf $(BUILD_DIR)

install: build
	cp $(BUILD_DIR)/$(BINARY) $(GOPATH)/bin/$(BINARY)

lint:
	golangci-lint run ./...

release-check:
	goreleaser check

release-snapshot:
	goreleaser release --snapshot --clean

sync-assets:
	@echo "Syncing skills and workflows to internal/assets/..."
	@rsync -av --delete skills/ internal/assets/skills/
	@cp workflows/pr-guardian/WORKFLOW.md internal/assets/workflows/pr-guardian.md
	@cp workflows/spec-to-test/WORKFLOW.md internal/assets/workflows/spec-to-test.md
	@cp workflows/regression-shield/WORKFLOW.md internal/assets/workflows/regression-shield.md
	@cp workflows/bug-hunter/WORKFLOW.md internal/assets/workflows/bug-hunter.md
	@echo "Done."
