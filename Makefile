VERSION ?= 1.0.6
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test vet dist clean
build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o dist/web-file-manager .

test:
	go test ./...

vet:
	go vet ./...

dist:
	mkdir -p dist
	rm -f dist/web-file-manager-* dist/SHA256SUMS
	GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/web-file-manager-linux-amd64 .
	GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/web-file-manager-linux-arm64 .
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/web-file-manager-windows-amd64.exe .
	GOOS=darwin  GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/web-file-manager-darwin-arm64 .
	cd dist && sha256sum web-file-manager-* > SHA256SUMS

clean:
	rm -rf dist
