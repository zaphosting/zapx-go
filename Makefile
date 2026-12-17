.PHONY: all build test generate update-spec lint integration

all: build test

build:
	go build ./...

test:
	go test ./zapx/...

update-spec:
	./scripts/update-spec.sh

generate:
	cd api && go generate ./...

lint:
	go vet ./...
	test -z "$$(gofmt -l zapx)"

# Read-only tests against the real API. Needs ZAPX_TOKEN.
integration:
	go test -tags integration -run Integration -v ./zapx/...
