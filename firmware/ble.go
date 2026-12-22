//go:build tinygo

package main

import (
	"errors"
	"runtime"
	"time"

	"tinygo.org/x/bluetooth"
)

const (
	bleScanTimeout   = 30 * time.Second
	bleSubscribeTime = 30 * time.Second
	bleRetryDelay    = time.Second
)

var bleAdapter = bluetooth.DefaultAdapter

var (
	uuidScaleService = mustParseUUID("78b2")
	uuidPerson       = mustParseUUID("8a82")
	uuidWeight       = mustParseUUID("8a21")
	uuidBody         = mustParseUUID("8a22")
	uuidCommand      = mustParseUUID("8a81")
)

func mustParseUUID(s string) bluetooth.UUID {
	u, err := bluetooth.ParseUUID(s)
	if err != nil {
		panic("invalid UUID " + s + ": " + err.Error())
	}

	return u
}

type scaleMonitor struct {
	cfg          Config
	pub          *publisher
	state        *scaleState
	targetMAC    bluetooth.MAC
	disconnected chan struct{}
	synced       bool
	nextResync   time.Time
	resync       func() bool
	wifiUp       func() error
	wifiDown     func()
}

func runScaleMonitor(cfg Config, synced bool, resync func() bool, wifiUp func() error, wifiDown func()) {
	monitor := &scaleMonitor{
		cfg:          cfg,
		pub:          newPublisher(cfg),
		state:        new(scaleState),
		targetMAC:    parseMAC(cfg.DeviceID),
		disconnected: make(chan struct{}, 1),
		synced:       synced,
		resync:       resync,
		wifiUp:       wifiUp,
		wifiDown:     wifiDown,
	}

	bleAdapter.SetConnectionStateHandler(func(_ bluetooth.Device, state bluetooth.ConnectionState) {
		if !state.Connected {
			select {
			case monitor.disconnected <- struct{}{}:
			default:
			}
		}
	})

	for {
		if err := bleAdapter.Enable(); err == nil {
			break
		} else {
			println("BLE init failed:", err.Error())
		}

		time.Sleep(3 * time.Second)
	}

	println("BLE ready, monitoring scale", cfg.DeviceID)

	monitor.nextResync = time.Now().Add(time.Hour)
	if deferredWiFi {
		if !monitor.synced {
			monitor.nextResync = time.Now()
		}
	} else if !monitor.synced {
		monitor.nextResync = time.Now().Add(ntpRetryDelay)
	}

	for {
		if !deferredWiFi {
			monitor.syncIfDue()
		}

		if err := monitor.scan(); err != nil {
			println("scale scan:", err.Error())
		}

		time.Sleep(bleRetryDelay)
	}
}

func (m *scaleMonitor) syncIfDue() {
	if m.resync == nil || time.Now().Before(m.nextResync) {
		return
	}

	if m.resync() {
		m.synced = true
		m.nextResync = time.Now().Add(time.Hour)
	} else if m.synced {
		m.nextResync = time.Now().Add(time.Hour)
	} else {
		m.nextResync = time.Now().Add(ntpRetryDelay)
	}
}

func (m *scaleMonitor) publish() {
	if !m.state.hasUpdates() {
		return
	}

	if m.wifiUp == nil {
		if err := m.pub.publishUpdates(m.state); err != nil {
			println("MQTT publish failed:", err.Error())
		}

		return
	}

	if err := m.wifiUp(); err != nil {
		println("WiFi connection failed:", err.Error())

		if m.wifiDown != nil {
			m.wifiDown()
		}

		return
	}

	m.syncIfDue()
	publishErr := m.pub.publishUpdates(m.state)

	if m.wifiDown != nil {
		m.wifiDown()
	}

	if publishErr != nil {
		println("MQTT publish failed:", publishErr.Error())
	}
}

func parseMAC(value string) bluetooth.MAC {
	normalized := make([]byte, 0, len(value))

	for i := range len(value) {
		c := value[i]
		if c >= 'a' && c <= 'f' {
			c -= 'a' - 'A'
		}

		if c == '-' {
			c = ':'
		}

		normalized = append(normalized, c)
	}

	mac, err := bluetooth.ParseMAC(string(normalized))
	if err != nil {
		println("invalid scale address:", value)

		return bluetooth.MAC{}
	}

	return mac
}

func (m *scaleMonitor) scan() error {
	println("scanning for scale...")

	addr, ok, err := waitForScale(m.targetMAC, bleScanTimeout)
	if err != nil {
		return err
	}

	if !ok {
		println("scale not found in scan window")

		return nil
	}

	// Drop a stale disconnect event from a previous connection.
	select {
	case <-m.disconnected:
	default:
	}

	println("scale found, connecting")
	runtime.GC()

	if deferredWiFi && !m.synced && m.wifiUp != nil && !time.Now().Before(m.nextResync) {
		if err := m.wifiUp(); err != nil {
			println("WiFi connection failed:", err.Error())

			if m.wifiDown != nil {
				m.wifiDown()
			}

			return err
		}

		m.syncIfDue()

		if m.wifiDown != nil {
			m.wifiDown()
		}
	}

	device, err := bleAdapter.Connect(addr, bluetooth.ConnectionParams{})
	if err != nil {
		return errors.New("connect: " + err.Error())
	}

	err = m.handleSession(device)

	if disconnectErr := device.Disconnect(); disconnectErr != nil {
		println("disconnect:", disconnectErr.Error())
	}

	m.publish()

	return err
}

func waitForScale(mac bluetooth.MAC, timeout time.Duration) (bluetooth.Address, bool, error) {
	// Scanning runs on the current goroutine: spawning a helper goroutine costs
	// another 6KB stack, which classic ESP32 cannot spare next to WiFi+BLE.
	var (
		found bool
		addr  bluetooth.Address
	)

	err := bleAdapter.ScanWithTimeout(func(adapter *bluetooth.Adapter, result bluetooth.ScanResult) {
		if result.Address.MAC == mac {
			found = true
			addr = result.Address
			_ = adapter.StopScan()
		}
	}, timeout)
	if err != nil {
		return bluetooth.Address{}, false, errors.New("scan: " + err.Error())
	}

	return addr, found, nil
}

type scaleCharacteristics struct {
	person      bluetooth.DeviceCharacteristic
	weight      bluetooth.DeviceCharacteristic
	body        bluetooth.DeviceCharacteristic
	command     bluetooth.DeviceCharacteristic
	havePerson  bool
	haveWeight  bool
	haveBody    bool
	haveCommand bool
}

func (s *scaleCharacteristics) add(c bluetooth.DeviceCharacteristic) {
	switch c.UUID() {
	case uuidPerson:
		s.person, s.havePerson = c, true
	case uuidWeight:
		s.weight, s.haveWeight = c, true
	case uuidBody:
		s.body, s.haveBody = c, true
	case uuidCommand:
		s.command, s.haveCommand = c, true
	}
}

func (s *scaleCharacteristics) has(u bluetooth.UUID) bool {
	switch u {
	case uuidPerson:
		return s.havePerson
	case uuidWeight:
		return s.haveWeight
	case uuidBody:
		return s.haveBody
	case uuidCommand:
		return s.haveCommand
	}

	return false
}

func (m *scaleMonitor) handleSession(device bluetooth.Device) error {
	println("discovering scale services...")

	services, err := device.DiscoverServices([]bluetooth.UUID{uuidScaleService})
	if err != nil {
		println("scale service not found, scanning all services")

		services, err = device.DiscoverServices(nil)
		if err != nil {
			return errors.New("discover services: " + err.Error())
		}
	}

	wanted := []bluetooth.UUID{uuidPerson, uuidWeight, uuidBody, uuidCommand}
	var chars scaleCharacteristics

	for i := range services {
		svc := services[i]

		characteristics, err := svc.DiscoverCharacteristics(wanted)
		if err != nil {
			continue
		}

		for j := range characteristics {
			chars.add(characteristics[j])
		}
	}

	if !chars.havePerson || !chars.haveWeight || !chars.haveBody || !chars.haveCommand {
		println("falling back to per-characteristic discovery")

		for i := range services {
			svc := services[i]
			for j := range wanted {
				if chars.has(wanted[j]) {
					continue
				}

				found, err := svc.DiscoverCharacteristics([]bluetooth.UUID{wanted[j]})
				if err != nil {
					continue
				}

				for k := range found {
					chars.add(found[k])
				}
			}
		}
	}

	if !chars.havePerson || !chars.haveWeight || !chars.haveBody {
		return errors.New("scale characteristics not found")
	}

	// Service and characteristic discovery allocates enough temporary maps and
	// slices to exhaust the classic ESP32 heap if they are kept until the next
	// automatic collection.
	services = nil
	wanted = nil
	runtime.GC()

	println("subscribing to scale characteristics...")

	metrics := make(chan PartialMetric, 8)
	onData := func(buf []byte) {
		var metric PartialMetric

		if err := decodeInto(buf, m.cfg.TimeOffset, &metric); err != nil {
			println("decode:", err.Error())

			return
		}

		select {
		case metrics <- metric:
		default:
		}
	}

	if err := chars.person.EnableNotifications(onData); err != nil {
		return errors.New("subscribe person: " + err.Error())
	}

	if err := chars.weight.EnableNotifications(onData); err != nil {
		return errors.New("subscribe weight: " + err.Error())
	}

	if err := chars.body.EnableNotifications(onData); err != nil {
		return errors.New("subscribe body: " + err.Error())
	}

	println("scale subscribed")

	if chars.haveCommand {
		if !m.synced {
			println("scale time skipped: NTP not synced")
		} else {
			payload := generateTime()

			var writeErr error

			switch {
			case chars.command.Permissions().Write():
				_, writeErr = chars.command.Write(payload)
			case chars.command.Permissions().WriteWithoutResponse():
				_, writeErr = chars.command.WriteWithoutResponse(payload)
			default:
				writeErr = errors.New("scale command characteristic is not writable")
			}

			if writeErr != nil {
				println("write scale time:", writeErr.Error())
			} else {
				println("scale time sent")
			}
		}
	} else {
		println("scale command characteristic not found")
	}

	println("waiting for measurements...")

	timer := time.NewTimer(bleSubscribeTime)
	defer timer.Stop()

wait:
	for {
		select {
		case metric := <-metrics:
			m.state.apply(m.cfg, &metric)
		case <-m.disconnected:
			println("scale disconnected")
			break wait
		case <-timer.C:
			break wait
		}
	}

	// Apply any notifications still queued.
	for {
		select {
		case metric := <-metrics:
			m.state.apply(m.cfg, &metric)
		default:
			return nil
		}
	}
}
