package scale

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/go-ble/ble"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/plugins"
)

type fakeClient struct {
	addr    ble.Addr
	name    string
	profile *ble.Profile

	discoverErr  error
	subscribeErr error
	writeErr     error
	clearErr     error
	cancelErr    error

	mu           sync.Mutex
	subscribed   []*ble.Characteristic
	written      [][]byte
	cleared      bool
	cancelled    bool
	disconnected chan struct{}
}

func newFakeClient() *fakeClient {
	return &fakeClient{
		addr:         ble.NewAddr("AA:BB:CC:DD:EE:FF"),
		name:         "Medisana",
		profile:      testProfile(),
		disconnected: make(chan struct{}),
	}
}

func (c *fakeClient) Addr() ble.Addr                { return c.addr }
func (c *fakeClient) Name() string                  { return c.name }
func (c *fakeClient) Profile() *ble.Profile         { return c.profile }
func (c *fakeClient) ReadRSSI() int                 { return 0 }
func (c *fakeClient) Conn() ble.Conn                { return nil }
func (c *fakeClient) Disconnected() <-chan struct{} { return c.disconnected }

func (c *fakeClient) DiscoverProfile(bool) (*ble.Profile, error) {
	return c.profile, c.discoverErr
}

func (c *fakeClient) DiscoverServices([]ble.UUID) ([]*ble.Service, error) {
	return nil, nil
}

func (c *fakeClient) DiscoverIncludedServices([]ble.UUID, *ble.Service) ([]*ble.Service, error) {
	return nil, nil
}

func (c *fakeClient) DiscoverCharacteristics([]ble.UUID, *ble.Service) ([]*ble.Characteristic, error) {
	return nil, nil
}

func (c *fakeClient) DiscoverDescriptors([]ble.UUID, *ble.Characteristic) ([]*ble.Descriptor, error) {
	return nil, nil
}

func (c *fakeClient) ReadCharacteristic(*ble.Characteristic) ([]byte, error) {
	return nil, nil
}

func (c *fakeClient) ReadLongCharacteristic(*ble.Characteristic) ([]byte, error) {
	return nil, nil
}

func (c *fakeClient) WriteCharacteristic(_ *ble.Characteristic, value []byte, _ bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.written = append(c.written, append([]byte(nil), value...))

	return c.writeErr
}

func (c *fakeClient) ReadDescriptor(*ble.Descriptor) ([]byte, error) {
	return nil, nil
}

func (c *fakeClient) WriteDescriptor(*ble.Descriptor, []byte) error {
	return nil
}

func (c *fakeClient) ExchangeMTU(int) (int, error) {
	return 0, nil
}

func (c *fakeClient) Subscribe(characteristic *ble.Characteristic, _ bool, _ ble.NotificationHandler) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.subscribed = append(c.subscribed, characteristic)

	return c.subscribeErr
}

func (c *fakeClient) Unsubscribe(*ble.Characteristic, bool) error {
	return nil
}

func (c *fakeClient) ClearSubscriptions() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cleared = true

	return c.clearErr
}

func (c *fakeClient) CancelConnection() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cancelled = true

	return c.cancelErr
}

func testProfile() *ble.Profile {
	return &ble.Profile{
		Services: []*ble.Service{{
			UUID: ble.UUID16(0x8a20),
			Characteristics: []*ble.Characteristic{
				{UUID: ble.UUID16(0x8a21)},
				{UUID: ble.UUID16(0x8a22)},
				{UUID: ble.UUID16(0x8a82)},
				{UUID: ble.UUID16(0x8a81)},
				{UUID: ble.UUID16(0x1234)},
			},
		}},
	}
}

func newBluetoothMonitor() *Monitor {
	cfg := config.Config{
		ScanDuration: config.Duration{Duration: time.Minute},
	}

	return New(cfg, plugins.NewManager(cfg, testLogger()), testLogger())
}

func TestExplore(t *testing.T) {
	client := newFakeClient()

	require.NoError(t, newBluetoothMonitor().explore(client, client.profile))

	assert.Len(t, client.subscribed, 3)
	require.Len(t, client.written, 1)
	assert.Len(t, client.written[0], 5)
	assert.Equal(t, byte(2), client.written[0][0])
}

func TestExploreErrors(t *testing.T) {
	client := newFakeClient()
	client.subscribeErr = errors.New("subscribe failed")

	require.Error(t, newBluetoothMonitor().explore(client, client.profile))

	client = newFakeClient()
	client.writeErr = errors.New("write failed")

	require.Error(t, newBluetoothMonitor().explore(client, client.profile))
}

func TestHandleConnection(t *testing.T) {
	client := newFakeClient()

	require.NoError(t, newBluetoothMonitor().handleConnection(context.Background(), client))

	assert.Len(t, client.subscribed, 3)
	assert.Len(t, client.written, 1)
}

func TestHandleConnectionDiscoverError(t *testing.T) {
	client := newFakeClient()
	client.discoverErr = errors.New("discover failed")

	require.Error(t, newBluetoothMonitor().handleConnection(context.Background(), client))
}

func TestDisconnect(t *testing.T) {
	client := newFakeClient()

	newBluetoothMonitor().disconnect(client)

	assert.True(t, client.cleared)
	assert.True(t, client.cancelled)
}

func TestWatchBluetoothHang(t *testing.T) {
	monitor := newBluetoothMonitor()

	called := false
	monitor.watchBluetoothHang(make(chan struct{}), -11*time.Second, func() {
		called = true
	})
	require.True(t, called)

	connected := make(chan struct{})
	close(connected)

	monitor.watchBluetoothHang(connected, time.Hour, func() {
		t.Error("watchdog fired for a finished scan")
	})
}

func TestConnectWithoutDevice(t *testing.T) {
	ble.SetDefaultDevice(nil)

	_, err := newBluetoothMonitor().connect(context.Background(), func(ble.Advertisement) bool {
		return true
	})
	require.Error(t, err)
}

func TestBluetoothDeviceError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	monitor := newBluetoothMonitor()
	monitor.cfg.DeviceID = "AA:BB:CC:DD:EE:FF"

	require.Error(t, monitor.bluetooth(ctx))
}
