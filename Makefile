APP := gimble-ros
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.1.0)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: build build-linux package-deb clean sanity install-hooks test

sanity:
	./tests/sanity.sh

test:
	go test ./gimble-ros/...

install-hooks:
	cp scripts/pre-push .git/hooks/pre-push
	chmod +x .git/hooks/pre-push
	@echo "Pre-push hook installed. Tests will run before each push."
	./tests/sanity.sh

build:
	go build -ldflags "$(LDFLAGS)" -o gimble-ros/gim ./gimble-ros/cmd/gim
	go build -ldflags "$(LDFLAGS)" -o gimble-ros/telemetry ./gimble-ros/cmd/telemetry

build-linux:
	mkdir -p dist
	GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/gim-linux-amd64 ./gimble-ros/cmd/gim
	GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/telemetry-linux-amd64 ./gimble-ros/cmd/telemetry
	GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o dist/gim-linux-arm64 ./gimble-ros/cmd/gim
	GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o dist/telemetry-linux-arm64 ./gimble-ros/cmd/telemetry

package-deb: build-linux
	./scripts/package-deb.sh $(VERSION) amd64
	./scripts/package-deb.sh $(VERSION) arm64

clean:
	rm -rf dist .pkg gimble-ros/gim gimble-ros/telemetry
