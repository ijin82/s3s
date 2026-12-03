APP := s3s
VERSION ?= 1.0.0
CGO_ENABLED ?= 0
LDFLAGS := -s -w -X s3s/internal/buildinfo.Version=$(VERSION)

.PHONY: build test test-race vet fmt fmt-check check clean

build:
	CGO_ENABLED=$(CGO_ENABLED) go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(APP) ./cmd/s3s

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "$$out"; exit 1; fi

check: fmt-check vet test

clean:
	rm -rf bin
