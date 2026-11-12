BIN := tvmon
DIST := dist

.PHONY: build test linux-amd64 linux-arm64 linux clean

build:
	go build -o $(BIN) ./cmd/tvmon

test:
	go vet ./...
	go test ./...

# Static binaries (pure-Go SQLite, no cgo) that run on a stock Debian LXC.
linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o $(DIST)/$(BIN)-linux-amd64 ./cmd/tvmon

linux-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags='-s -w' -o $(DIST)/$(BIN)-linux-arm64 ./cmd/tvmon

linux: linux-amd64 linux-arm64

clean:
	rm -rf $(BIN) $(DIST)
