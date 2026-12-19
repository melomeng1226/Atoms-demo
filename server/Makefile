.PHONY: run build test tidy
run:
	GOPROXY=https://goproxy.cn,direct GOTOOLCHAIN=local go run ./cmd/server
build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/atoms-go ./cmd/server
test:
	go test ./...
tidy:
	GOPROXY=https://goproxy.cn,direct GOTOOLCHAIN=local go mod tidy
