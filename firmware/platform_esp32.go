//go:build tinygo && esp32

package main

// Classic ESP32 has only ~88KB of Go heap after the reserved BT/WiFi regions.
const lowMemory = true

// Keep WiFi disconnected while scanning and only bring it up to publish new
// measurements; classic ESP32 cannot comfortably run WiFi association and BLE
// scanning at the same time.
const deferredWiFi = true
