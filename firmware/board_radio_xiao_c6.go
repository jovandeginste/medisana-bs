//go:build tinygo && xiao_esp32c6

package main

import "machine"

// initBoardRadio enables the RF switch on the Seeed XIAO ESP32C6.
// GPIO3 low powers the RF front-end; GPIO14 low selects the built-in antenna.
func initBoardRadio() {
	rfSwitch := machine.GPIO3
	rfSwitch.Configure(machine.PinConfig{Mode: machine.PinOutput})
	rfSwitch.Low()

	antenna := machine.GPIO14
	antenna.Configure(machine.PinConfig{Mode: machine.PinOutput})
	antenna.Low()
}
