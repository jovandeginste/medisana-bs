bin := medisana-bs
build_dir := build
version := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
ldflags := -s -w -X main.version=$(version)

# TinyGo toolchains for the ESP32 firmware.
# - `tinygo`: stable 0.45 (official build with Xtensa backend) for ESP32-S3.
# - `tinygo-dev`: pinned 0.46.0-dev source build (RISC-V) for C3/C5/C6, whose
#   pinned espradio module needs 0.46.
# - `tinygo-xtensa-dev`: official 0.46.0-dev prebuilt, needed for classic
#   ESP32 (0.45 has Xtensa but no machine.Flash on the original ESP32).
# Outside the Nix shell set `tinygo_dev=...` / `tinygo_xtensa_dev=...`.
tinygo ?= tinygo
ifdef TINYGO_DEV
tinygo_dev ?= $(TINYGO_DEV)
else
tinygo_dev ?= $(tinygo)
endif
ifdef TINYGO_XTENSA_DEV
tinygo_xtensa_dev ?= $(TINYGO_XTENSA_DEV)
else
tinygo_xtensa_dev ?= $(tinygo_dev)
endif
firmware_dir := firmware
esp32_flags := -opt=z -tags=noslog
ESP32_TARGET ?= xiao-esp32c6
ifneq (,$(findstring esp32s3,$(ESP32_TARGET)))
ESP32_COMPILER ?= $(tinygo)
else ifneq (,$(findstring esp32c,$(ESP32_TARGET)))
ESP32_COMPILER ?= $(tinygo_dev)
else
ESP32_COMPILER ?= $(tinygo_xtensa_dev)
# Classic ESP32 leaves only ~88KB Go heap after the reserved BT/WiFi regions.
esp32_flags += -stack-size=6KB
endif

.PHONY: all build test lint generate deps clean arm6 arm7 linux32 linux64 pi pi-service \
	esp32 esp32c6 esp32c5 esp32c3 esp32s3 esp32-build esp32-flash esp32-test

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

# ESP32 firmware, built with TinyGo from ./firmware. Any TinyGo board target
# for the same chip works, e.g. `make esp32c6 ESP32_TARGET=waveshare-esp32c6-lcd-1.47`.
# `make esp32` builds for the original ESP32 (classic Xtensa).
esp32:
	@$(MAKE) --no-print-directory esp32-build ESP32_TARGET=esp32-generic

esp32c6:
	@$(MAKE) --no-print-directory esp32-build ESP32_TARGET=xiao-esp32c6

esp32c5:
	@$(MAKE) --no-print-directory esp32-build ESP32_TARGET=esp32c5-devkitc-1

esp32c3:
	@$(MAKE) --no-print-directory esp32-build ESP32_TARGET=xiao-esp32c3

esp32s3:
	@$(MAKE) --no-print-directory esp32-build ESP32_TARGET=xiao-esp32s3

esp32-build:
	mkdir -p $(build_dir)
	cd $(firmware_dir) && $(ESP32_COMPILER) build -target=$(ESP32_TARGET) $(esp32_flags) -size short \
		-o ../$(build_dir)/medisana-bs-esp32-$(ESP32_TARGET).bin .

esp32-flash:
	cd $(firmware_dir) && $(ESP32_COMPILER) flash -target=$(ESP32_TARGET) $(esp32_flags) -monitor .

esp32-test:
	cd $(firmware_dir) && go test ./...
