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
