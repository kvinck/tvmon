BIN := tvmon
DIST := dist

.PHONY: web build test linux-amd64 linux-arm64 linux clean

# The React frontend is embedded into the binary, so every Go build target
# rebuilds it first.
node_modules: package.json package-lock.json
	npm ci
	@touch node_modules

web: node_modules
	npm run build

build: web
	go build -o $(BIN) ./cmd/tvmon

test: node_modules
	go vet ./...
	go test ./...
	npm run lint
	npm test

# Static binaries (pure-Go SQLite, no cgo) that run on a stock Debian LXC.
linux-amd64: web
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o $(DIST)/$(BIN)-linux-amd64 ./cmd/tvmon

linux-arm64: web
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags='-s -w' -o $(DIST)/$(BIN)-linux-arm64 ./cmd/tvmon

linux: linux-amd64 linux-arm64

clean:
	rm -rf $(BIN) $(DIST) internal/web/dist/app
