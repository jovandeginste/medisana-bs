//go:build tinygo && esp32

package main

// Classic ESP32 has only ~88KB of Go heap after the reserved BT/WiFi regions.
const lowMemory = true
