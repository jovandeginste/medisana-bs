//go:build tinygo

package main

import (
	"machine"
	"net/netip"
	"runtime"
	"time"

	"tinygo.org/x/drivers/netdev"
	nl "tinygo.org/x/drivers/netlink"
	"tinygo.org/x/espradio"
	linkpkg "tinygo.org/x/espradio/netlink"
)

const (
	setupAPAddress = "192.168.4.1"
	ntpRetryDelay  = 5 * time.Second
)

func main() {
	time.Sleep(2 * time.Second)

	println("medisana-bs ESP32 starting")
	initBoardRadio()

	store, err := openStorage()
	if err != nil {
		for {
			println("storage init failed:", err.Error())
			time.Sleep(5 * time.Second)
		}
	}

	portalStore = store

	cfg, found, err := store.loadConfig()
	if err != nil {
		println("config invalid, using defaults:", err.Error())
		cfg = DefaultConfig()
		found = false
	}

	activeConfig = cfg

	if !found || cfg.WiFiSSID == "" || store.forceAP() {
		mode := "Setup AP (no WiFi configured)"
		if found && cfg.WiFiSSID != "" {
			mode = "Setup AP (WiFi connection failed)"
		}

		runSetupAP(mode)

		return
	}

	link := newStationLink()
	host := cfg.NTPHost
	if host == "" {
		host = defaultNTPHost
	}

	var (
		synced   bool
		wifiUp   func() error
		wifiDown func()
	)

	if deferredWiFi {
		println("initializing WiFi for on-demand use")
		if err := espradio.Enable(espradio.Config{}); err != nil {
			println("WiFi init failed:", err.Error())
		}

		wifiUp = func() error {
			println("connecting to WiFi", cfg.WiFiSSID)
			if err := connectStation(cfg, link); err != nil {
				println("WiFi connection failed:", err.Error())
				println("rebooting into setup AP")

				if markErr := store.setForceAP(true); markErr != nil {
					println("could not store force-AP marker:", markErr.Error())
				}

				time.Sleep(250 * time.Millisecond)
				machine.CPUReset()

				return err
			}

			println("WiFi connected")

			return nil
		}
		wifiDown = func() {
			link.NetDisconnect()

			if err := espradio.Stop(); err != nil {
				println("WiFi stop failed:", err.Error())
			} else {
				println("WiFi disconnected")
			}
		}
	} else {
		println("connecting to WiFi", cfg.WiFiSSID)

		if err := connectStation(cfg, link); err != nil {
			println("WiFi connection failed:", err.Error())
			println("rebooting into setup AP")

			if markErr := store.setForceAP(true); markErr != nil {
				println("could not store force-AP marker:", markErr.Error())
			}

			time.Sleep(250 * time.Millisecond)
			machine.CPUReset()

			return
		}

		ip := setupAPAddress
		if addr, addrErr := link.Addr(); addrErr == nil {
			ip = addr.String()
		}

		println("WiFi connected, IP:", ip)

		if !lowMemory {
			servePortal(link, "Station mode", ip)
		}

		for attempt := 0; attempt < 2; attempt++ {
			if syncNTP(link, host) {
				synced = true
				break
			}
			if attempt == 0 {
				time.Sleep(ntpRetryDelay)
			}
		}
	}

	runtime.GC()
	runScaleMonitor(cfg, synced, func() bool { return syncNTP(link, host) }, wifiUp, wifiDown)
}

func newStationLink() *linkpkg.Esplink {
	// Keep TCP buffers modest: classic ESP32 has only ~88KB of Go heap.
	link := &linkpkg.Esplink{
		TCP: linkpkg.TCPConfig{
			PoolSize:  2,
			QueueSize: 2,
			TxBufSize: 1024,
			RxBufSize: 512,
		},
	}
	netdev.UseNetdev(link)

	return link
}

func connectStation(cfg Config, link *linkpkg.Esplink) error {
	var lastErr error

	for attempt := 1; attempt <= 2; attempt++ {
		println("WiFi attempt", attempt)

		err := link.NetConnect(&nl.ConnectParams{
			Ssid:       cfg.WiFiSSID,
			Passphrase: cfg.WiFiPassword,
			Hostname:   "medisana-bs",
		})
		if err == nil {
			return nil
		}

		lastErr = err
		println("WiFi attempt failed:", err.Error())
		time.Sleep(2 * time.Second)
	}

	return lastErr
}

func runSetupAP(mode string) {
	link := &linkpkg.Esplink{}

	println("starting setup AP", setupAPSSID)

	err := link.NetConnectAP(linkpkg.APConnectParams{
		APConfig: espradio.APConfig{
			SSID:     setupAPSSID,
			Password: setupAPPassword,
			Channel:  6,
		},
		StaticAddr:       netip.MustParseAddr(setupAPAddress),
		EnableDHCPServer: true,
		MaxUDPPorts:      2,
		MaxTCPPorts:      2,
		PassivePeers:     16,
	})
	if err != nil {
		for {
			println("setup AP failed:", err.Error())
			time.Sleep(5 * time.Second)
		}
	}

	println("setup AP ready at http://" + setupAPAddress)
	servePortal(link, mode, setupAPAddress)

	for {
		time.Sleep(time.Hour)
	}
}

func syncNTP(link *linkpkg.Esplink, host string) bool {
	offset, err := link.NTP(host, 5*time.Second, 2)
	if err != nil {
		println("NTP sync failed:", err.Error())

		return false
	}

	runtime.AdjustTimeOffset(int64(offset))
	println("NTP time synchronised")

	return true
}
