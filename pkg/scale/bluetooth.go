package scale

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/go-ble/ble"
	"github.com/go-ble/ble/examples/lib/dev"

	"github.com/jovandeginste/medisana-bs/pkg/model"
)

const (
	charPersonShort  = "8a82"                                 // person data
	charWeightShort  = "8a21"                                 // weight data
	charBodyShort    = "8a22"                                 // body data
	charCommandShort = "8a81"                                 // command register
	charPerson       = "00008a82-0000-1000-8000-00805f9b34fb" // person data
	charWeight       = "00008a21-0000-1000-8000-00805f9b34fb" // weight data
	charBody         = "00008a22-0000-1000-8000-00805f9b34fb" // body data
	charCommand      = "00008a81-0000-1000-8000-00805f9b34fb" // command register
)

var errBluetoothHang = errors.New("scan did not finish in time - hardware hang?")

// bluetooth runs the bluetooth cycle forever, scanning for some time and processing results.
func (m *Monitor) bluetooth(ctx context.Context) error {
	d, err := dev.NewDevice(m.cfg.Device)
	if err != nil {
		return fmt.Errorf("can't use device %q: %w", m.cfg.Device, err)
	}

	ble.SetDefaultDevice(d)

	filter := func(a ble.Advertisement) bool {
		return strings.EqualFold(a.Addr().String(), m.cfg.DeviceID)
	}

	for {
		err := m.scan(ctx, filter)

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("scan failed: %w", err)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Second):
		}
	}
}

func (m *Monitor) scan(ctx context.Context, filter ble.AdvFilter) error {
	cln, err := m.connect(ctx, filter)
	if err != nil {
		return err
	}

	defer m.disconnect(cln)

	return m.handleConnection(ctx, cln)
}

func (m *Monitor) connect(ctx context.Context, filter ble.AdvFilter) (ble.Client, error) {
	timeout := m.cfg.ScanDuration.AsTimeDuration()

	m.log.Info("starting scan...", "expected_return", time.Now().Add(timeout))

	scanCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	scanCtx = ble.WithSigHandler(scanCtx, cancel)

	connected := make(chan struct{})
	defer close(connected)

	hang := make(chan struct{}, 1)

	go m.watchBluetoothHang(connected, timeout, func() {
		hang <- struct{}{}

		cancel()
	})

	m.log.Info("connecting...")

	// Run ble.Connect in its own goroutine: the library can block forever on its
	// internal channel when the scan context is cancelled before an advertisement
	// arrives, so the watchdog must be able to give up on it.
	var (
		result = make(chan connectResult)
		abort  = make(chan struct{})
	)

	defer close(abort)

	go func() {
		client, err := ble.Connect(scanCtx, filter)

		select {
		case result <- connectResult{client: client, err: err}:
		case <-abort:
			if client != nil {
				if err := client.CancelConnection(); err != nil {
					m.log.Warn("Could not cancel abandoned connection", "err", err)
				}
			}
		}
	}()

	select {
	case res := <-result:
		if res.err != nil {
			select {
			case <-hang:
				return nil, errBluetoothHang
			default:
				return nil, fmt.Errorf("scan timeout: %w", res.err)
			}
		}

		return res.client, nil
	case <-hang:
		return nil, errBluetoothHang
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type connectResult struct {
	client ble.Client
	err    error
}

func (m *Monitor) handleConnection(ctx context.Context, cln ble.Client) error {
	// Normally, the connection is disconnected by us after our exploration.
	// However, it can be asynchronously disconnected by the remote peripheral.
	go func(cln ble.Client) {
		select {
		case <-cln.Disconnected():
			m.log.Info("client disconnected", "addr", cln.Addr())
		case <-time.After(m.cfg.Sub.AsTimeDuration()):
			m.log.Info("client timed out", "addr", cln.Addr())
		}
	}(cln)

	m.log.Info("client connected", "addr", cln.Addr())
	m.log.Info("discovering profile...")

	p, err := cln.DiscoverProfile(true)
	if err != nil {
		return fmt.Errorf("can't discover profile: %w", err)
	}

	m.log.Info("device info", "addr", cln.Addr(), "name", cln.Name())

	if err := m.explore(cln, p); err != nil {
		m.log.Error("error while exploring device", "err", err)
	}

	m.log.Info("discovery done, waiting before disconnecting", "seconds", m.cfg.Sub.AsTimeDuration().Seconds())

	select {
	case <-ctx.Done():
		return nil
	case <-time.After(m.cfg.Sub.AsTimeDuration()):
	}

	go m.debounce()

	return nil
}

// watchBluetoothHang calls onHang when the connection attempt takes too long.
func (m *Monitor) watchBluetoothHang(connected <-chan struct{}, timeout time.Duration, onHang func()) {
	// Add a few extra seconds head start to prevent race conditions.
	timer := time.NewTimer(10*time.Second + timeout)
	defer timer.Stop()

	select {
	case <-connected:
		m.log.Debug("scan finished in time")
	case <-timer.C:
		m.log.Error("scan did not finish in time - hardware hang?")
		onHang()
	}
}

func (m *Monitor) disconnect(cln ble.Client) {
	m.log.Info("disconnecting client", "addr", cln.Addr())

	if err := cln.ClearSubscriptions(); err != nil {
		m.log.Error("could not clear subscriptions", "err", err)
	}

	if err := cln.CancelConnection(); err != nil {
		m.log.Error("could not cancel connection", "err", err)
	}

	m.log.Info("disconnected")
}

func (m *Monitor) explore(cln ble.Client, p *ble.Profile) error {
	// First we subscribe to the metrics.
	for _, s := range p.Services {
		for _, c := range s.Characteristics {
			switch c.UUID.String() {
			case charWeightShort, charBodyShort, charPersonShort,
				charWeight, charBody, charPerson:
				h := func(req []byte) { go m.decodeData(req) }

				if err := cln.Subscribe(c, true, h); err != nil {
					return fmt.Errorf("subscribe failed: %w", err)
				}
			}
		}
	}

	// Then we send the current time (which triggers data transmission).
	for _, s := range p.Services {
		for _, c := range s.Characteristics {
			switch c.UUID.String() {
			case charCommandShort, charCommand:
			default:
				continue
			}

			m.log.Info("sending the time...")

			if err := cln.WriteCharacteristic(c, generateTime(), true); err != nil {
				return fmt.Errorf("error while writing command: %w", err)
			}

			m.log.Info("done")
		}
	}

	return nil
}

func generateTime() []byte {
	// The scale counts seconds since 1262304000 (2010-01-01T00:00:00Z).
	bs := make([]byte, 4)
	binary.LittleEndian.PutUint32(bs, uint32(time.Now().Unix())-1262304000)

	return append([]byte{2}, bs...)
}

func (m *Monitor) decodeData(req []byte) {
	result, err := Decode(req, m.cfg.TimeOffset)
	if err != nil {
		m.log.Warn("Could not decode data", "err", err, "raw", fmt.Sprintf("[% X]", req))

		return
	}

	select {
	case m.metrics <- result:
	case <-m.done:
	}
}

// decodePerson decodes the person data characteristic.
func decodePerson(data []byte) model.Person {
	/*
		fixed: byte 0                       [0x84]
		person: byte 2                      [1..8]
		gender: byte 4 (1=male, 2=female)   [1|2]
		age: byte 5                         [year]
		size: byte 6                        [cm]
		activity: byte 8 (0=normal, 3=high) [0|3]
	*/
	return model.Person{
		Valid:    data[0] == 0x84,
		Person:   decode8(data, 2),
		Gender:   decodeGender(data[4]),
		Age:      decode8(data, 5),
		Size:     decode8(data, 6),
		Activity: decodeActivity(data[8]),
	}
}

func decodeGender(data byte) string {
	if data == 1 {
		return "male"
	}

	return "female"
}

func decodeActivity(data byte) string {
	if data == 3 {
		return "high"
	}

	return "normal"
}

// decodeWeight decodes the weight data characteristic.
func decodeWeight(data []byte, timeOffset int) model.Weight {
	/*
		fixed: byte: 0                     [0x1d]
		weight: byte: 1 & 2                [kg*100]
		timestamp: byte 5-8                Unix timestamp
		person: byte 13                    [1..8]
	*/
	return model.Weight{
		Valid:     data[0] == 0x1d,
		Weight:    float32(decode16(data, 1)) / 100.0,
		Timestamp: sanitizeTimestamp(decode32(data, 5), timeOffset),
		Person:    decode8(data, 13),
	}
}

// decodeBody decodes the body data characteristic.
func decodeBody(data []byte, timeOffset int) model.Body {
	/*
		fixed: byte 0                      [0x6f]
		timestamp: byte 1-4                Unix timestamp
		person: byte 5                     [1..8]
		kcal: byte 6 & 7                   first nibble = 0xf, [kcal]
		fat: byte 8 & 9                    first nibble = 0xf, [fat*10]
		tbw: byte 10 & 11                  first nibble = 0xf, [tbw*10]
		muscle: byte 12 & 13               first nibble = 0xf, [muscle*10]
		bone: byte 14 & 15                 first nibble = 0xf, [bone*10]
	*/
	return model.Body{
		Valid:     data[0] == 0x6f,
		Timestamp: sanitizeTimestamp(decode32(data, 1), timeOffset),
		Person:    decode8(data, 5),
		Kcal:      decode16(data, 6),
		Fat:       smallValue(decode16(data, 8)),
		Tbw:       smallValue(decode16(data, 10)),
		Muscle:    smallValue(decode16(data, 12)),
		Bone:      smallValue(decode16(data, 14)),
	}
}

func smallValue(value int) float32 {
	return float32(0x0fff&value) / 10.0
}

func decode8(data []byte, firstByte int) int {
	return int(data[firstByte])
}

func decode16(data []byte, firstByte int) int {
	return int(binary.LittleEndian.Uint16(data[firstByte : firstByte+2]))
}

func decode32(data []byte, firstByte int) int {
	return int(binary.LittleEndian.Uint32(data[firstByte : firstByte+4]))
}

func sanitizeTimestamp(timestamp, timeOffset int) int {
	if timestamp >= math.MaxInt32 {
		return 0
	}

	if timestamp+timeOffset < math.MaxInt32 {
		return timestamp + timeOffset
	}

	return timestamp
}

// Decode converts a raw scale payload into a partial metric.
func Decode(data []byte, timeOffset int) (*model.PartialMetric, error) {
	if len(data) == 0 {
		return nil, errors.New("empty payload")
	}

	result := new(model.PartialMetric)

	switch data[0] {
	case 0x84:
		if len(data) < 9 {
			return nil, fmt.Errorf("person payload too short: %d bytes", len(data))
		}

		result.Person = decodePerson(data)
	case 0x1D:
		if len(data) < 14 {
			return nil, fmt.Errorf("weight payload too short: %d bytes", len(data))
		}

		result.Weight = decodeWeight(data, timeOffset)
	case 0x6F:
		if len(data) < 16 {
			return nil, fmt.Errorf("body payload too short: %d bytes", len(data))
		}

		result.Body = decodeBody(data, timeOffset)
	default:
		return nil, fmt.Errorf("unhandled data: [% X]", data)
	}

	return result, nil
}
