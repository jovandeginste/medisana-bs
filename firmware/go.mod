module github.com/jovandeginste/medisana-bs/firmware

go 1.27.4

require (
	github.com/soypat/lneto v0.4.1-0.20261215172149-d121c124f3d9
	github.com/soypat/natiu-mqtt v0.7.0
	tinygo.org/x/bluetooth v0.17.1-0.20261221003948-d38002f789af
	tinygo.org/x/drivers v0.37.0
	tinygo.org/x/espradio v0.6.1-0.20261219165959-d9a7d2abc8b0
)

require (
	github.com/go-ole/go-ole v1.2.6 // indirect
	github.com/godbus/dbus/v5 v5.1.0 // indirect
	github.com/saltosystems/winrt-go v0.0.0-20261015065339-8ef619c103a3 // indirect
	github.com/sirupsen/logrus v1.9.3 // indirect
	github.com/soypat/cyw43439 v0.2.1-0.20261217132633-a918de374e31 // indirect
	github.com/soypat/lcrypto v0.0.0-20261216174206-404456c8f75f // indirect
	github.com/soypat/seqs v0.0.0-20260125140838-2c1c6b1bd69e // indirect
	github.com/tinygo-org/cbgo v0.1.0 // indirect
	github.com/tinygo-org/pio v0.3.0 // indirect
	golang.org/x/exp v0.0.0-20260727155853-b88d891fe743 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

// Local fork of tinygo.org/x/bluetooth adding ATT indication support for the
// Medisana scale.
replace tinygo.org/x/bluetooth => ./bluetooth
