bin := medisana-bs
build_dir := build
version := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
ldflags := -s -w -X main.version=$(version)

.PHONY: all build test lint generate deps clean arm6 arm7 linux32 linux64 pi pi-service

all: arm6 arm7 linux32 linux64

# Build the binary for the local platform.
build: generate
	go build -mod vendor -trimpath -ldflags "$(ldflags)" -o $(build_dir)/$(bin)$(EXT) ./cmd/$(bin)

# Generate the templ views.
# The tool is always built for the host platform, even when cross compiling.
generate:
	mkdir -p bin
	GOOS= GOARCH= GOARM= go -C tools build -o ../bin/templ github.com/a-h/templ/cmd/templ
	./bin/templ generate

test:
	CGO_ENABLED=1 go test -race -mod vendor ./...

lint:
	mkdir -p bin
	go -C tools build -o ../bin/golangci-lint github.com/golangci/golangci-lint/v2/cmd/golangci-lint
	./bin/golangci-lint run --allow-parallel-runners

# Update, tidy and vendor the dependencies.
deps:
	go mod tidy
	go mod vendor
	cd tools && go mod tidy

arm6:
	GOOS=linux GOARCH=arm GOARM=6 $(MAKE) build EXT=.arm6

arm7:
	GOOS=linux GOARCH=arm GOARM=7 $(MAKE) build EXT=.arm7

linux64:
	GOOS=linux GOARCH=amd64 $(MAKE) build EXT=.linux64

linux32:
	GOOS=linux GOARCH=386 $(MAKE) build EXT=.linux32

pi: arm6
	rsync -vaiz build/$(bin).arm6 root@scale-pi:/opt/medisana-bs/
	ssh root@scale-pi systemctl restart medisana-bs
	sleep 5
	ssh root@scale-pi systemctl status medisana-bs

pi-service:
	rsync -vaiz dist/medisana-bs.service root@scale-pi:/etc/systemd/system/medisana-bs.service
	ssh root@scale-pi systemctl daemon-reload

clean:
	rm -rf build/* bin/*
