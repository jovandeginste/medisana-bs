# medisana-bs

Monitor a Medisana Bluetooth scale (BS410 and friends), keep a history per person and publish
new measurements through plugins.

This project is heavily inspired by [this Python project](https://github.com/keptenkurk/BS440).
It uses the same CSV format, so the output is compatible between the code bases.

## Setup

Copy `config.example.toml` to `config.toml` and adjust it:

* `deviceID`: the MAC address of your scale.
* `sub`: how long to stay connected (the scale needs some time to send everything).
* `timeOffset`: `1262304000` for a BS410, `0` for most other BS devices.
* `people`: the persons that use the scale, each with an ID (1-8).
* `plugins`: the plugins to enable. Every plugin is optional.

The configuration is read from `config.toml` by default. Use `--config` to point at another file.
Every setting can be overridden with an environment variable prefixed with `MEDISANA_BS_`, for
example `MEDISANA_BS_DEVICEID` or `MEDISANA_BS_SCANDURATION`. Flags win over environment variables,
which win over the configuration file.

## Build

Requires Go 1.27 or newer. All dependencies are vendored, so no network access is needed to build:

```sh
make build
```

This produces `build/medisana-bs`. The `Makefile` also supports cross compilation for the
Raspberry Pi: `make arm6`, `make arm7`, `make linux32`, `make linux64` or `make all`.

Other useful targets:

```sh
make test     # run the tests with the race detector
make lint     # run golangci-lint
make generate # regenerate the templ views
make deps     # tidy and vendor the dependencies
```

The build tools (`templ`, `golangci-lint`) live in their own module in `./tools` and are
built into `./bin`.

## Nix / direnv

`shell.nix` provides Go, gcc and three TinyGo toolchains:

- `tinygo` — stable 0.45.0, used for ESP32-S3 (nixpkgs' LLVM has no Xtensa backend)
- `tinygo-dev` — pinned 0.46.0-dev built from source, used for RISC-V ESP32-C3/C5/C6
- `tinygo-xtensa-dev` — official prebuilt 0.46.0-dev, used for classic ESP32 (0.45 has
  Xtensa but no `machine.Flash` there)

With [direnv](https://direnv.net/) run `direnv allow` once; otherwise use `nix-shell`. The first
shell entry downloads the official binaries and builds the dev snapshot from source, which takes
a minute or two; afterwards they are cached in the Nix store. The `tinygo-xtensa-dev` entry
tracks TinyGo's rolling `dev-latest` release (upstream replaces the asset; no versioned URL), so
Nix re-downloads it when the dev build changes. All `make` targets work inside the shell and pick
the right toolchain automatically.

## Run

```sh
./build/medisana-bs
```

Useful flags:

```sh
--config config.toml        # configuration file
--log-level debug           # debug, info, warn or error
--fakeit                    # replay payloads from ./testdata instead of using Bluetooth
--device-id AA:BB:CC:...    # override the configured scale address
```

Raw payloads can be decoded for debugging:

```sh
./build/medisana-bs decode 1dd61f00fe5427240e00000000020900000000
echo 6f5427240e021907caf04ef2bdf131f0000000 | ./build/medisana-bs decode
```

## Plugins

* `csv`: writes the full history of a person to `<Dir>/<person ID>.csv`.
* `mail`: sends an HTML overview of the latest measurements. Without `TemplateFile` the built-in
  [templ](https://templ.guide) template in `views/mail` is used.
* `mqtt`: publishes the last measurement to an MQTT broker, including Home Assistant auto discovery.
  Discovery and state messages are retained so Home Assistant recovers them after a restart.

## Project structure

```
cmd/medisana-bs/   command line entry point (cobra)
pkg/config/        configuration (viper for flags and environment, TOML for the file)
pkg/model/         persons, measurements and CSV import
pkg/plugins/       plugin registry and manager
pkg/plugins/csv/   CSV plugin
pkg/plugins/mail/  mail plugin
pkg/plugins/mqtt/  MQTT plugin
pkg/scale/         Bluetooth scanning, decoding and the measurement loop
views/mail/        templ email template
dist/              systemd unit for the Raspberry Pi
tools/             pinned build tools (own Go module)
```

Tests live next to the code they test and use [testify](https://github.com/stretchr/testify).

## Raspberry Pi

`dist/medisana-bs.service` is a systemd unit that runs the arm6 build from
`/opt/medisana-bs`. `make pi` builds and deploys it; `make pi-service` installs the unit.

## ESP32 (classic / C3 / C5 / C6 / S3)

`firmware/` contains a standalone TinyGo firmware for the BLE scale monitor. It speaks the same
payload protocol and publishes the same Home Assistant discovery and state topics through MQTT;
the CSV and mail plugins are not included. `firmware/bluetooth/` is a local fork of
`tinygo.org/x/bluetooth` (wired in through a `replace` in `firmware/go.mod`) with BLE
indications, write requests, and low-memory notification dispatch for the Medisana scale and
classic ESP32.

Supported chips: classic ESP32, ESP32-C3, ESP32-C5, ESP32-C6 and ESP32-S3 (BLE central + WiFi).
The pinned `tinygo-org/espradio` module needs a recent TinyGo dev/nightly (0.46.0-dev or newer)
for ESP32-C3/C5/C6. ESP32-S3 works with the stable 0.45.0 release (which includes the Xtensa
backend needed by S3). Classic ESP32 needs the official 0.46.0-dev build (0.46 added
`machine.Flash` for the original ESP32). In `shell.nix` the Makefile picks the right one
automatically; outside the shell set `tinygo_dev=/path/to/nightly-tinygo` for C3/C5/C6 and
`tinygo_xtensa_dev=/path/to/official-nightly` for classic ESP32 if your default `tinygo` is stable.

```sh
make esp32-test          # host-side tests for protocol, config, JSON and merging
make esp32               # classic ESP32 target (esp32-generic)
make esp32c6             # xiao-esp32c6 target
make esp32c5             # esp32c5-devkitc-1 target
make esp32c3             # xiao-esp32c3 target
make esp32s3             # xiao-esp32s3 target
make esp32c6 ESP32_TARGET=waveshare-esp32c6-lcd-1.47
make esp32-flash ESP32_TARGET=xiao-esp32c6
```

Set `tinygo=/path/to/tinygo` (stable/ESP32-S3), `tinygo_dev=/path/to/nightly-tinygo`
(C3/C5/C6) or `tinygo_xtensa_dev=/path/to/official-nightly` (classic ESP32) if the binaries are
not in `PATH`. The firmware only uses the chip, not board-specific pins, so any TinyGo board
target for that chip works (the XIAO ESP32C6 RF switch is handled automatically).

On first boot, or when the configured WiFi cannot be reached, the device starts the access point
`medisana-bs-setup` (password `medisana-bs`, portal at `http://192.168.4.1`). The portal lets you
set WiFi, scale Bluetooth address, time offset (`1262304000` for a BS410, `0` otherwise), MQTT
broker/credentials and optional names for people 1-8. In station mode the portal stays available on
the device's IP address; on classic ESP32 it is only available in setup AP mode because that chip
has just ~88 KB of Go heap left once the BT/WiFi reservations are taken. The Makefile builds
classic ESP32 with smaller goroutine stacks and the firmware uses smaller TCP buffers to fit.
Configuration is stored in two alternating raw flash sectors at the end of the 4 MB flash area,
so it survives reflashing and power loss during a save.

On classic ESP32 WiFi stays initialized but disconnected while BLE scanning. It is brought up on
demand: briefly when the scale is detected and NTP has not yet synced (the scale needs the time
command before it sends measurements), and once after a measurement to publish pending MQTT
updates, then stopped again before scanning resumes. Other targets keep the station link connected
for the portal and hourly NTP resync.

The scale clock is synchronised via NTP, with retries after startup if the network is not ready yet.
MQTT publishes use QoS 0 and plain TCP (`tcp://host:1883`; port 1883 is assumed when omitted). If
WiFi fails, the device sets a marker on flash and reboots into the setup access point, so it can be
reconfigured without reflashing.
