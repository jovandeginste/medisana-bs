package mqtt

import (
	"encoding/binary"
	"io"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/model"
)

const unreachableBroker = "tcp://127.0.0.1:1"

func testConfig() config.Config {
	return config.Config{
		Device: "bs410",
		Plugins: map[string]config.PluginConfig{
			"mqtt": {Host: unreachableBroker},
		},
	}
}

func testPerson() *model.PersonMetrics {
	return &model.PersonMetrics{
		Person: 2,
		Name:   "Jo",
		BodyMetrics: map[int]model.BodyMetric{
			100: {Timestamp: 100, Name: "Jo", Weight: 81},
		},
	}
}

func TestNew(t *testing.T) {
	plugin := New(testConfig())

	require.NotNil(t, plugin)
	assert.Equal(t, "MQTT", plugin.Name())
}

func TestParseDataWithoutMetrics(t *testing.T) {
	plugin := New(testConfig())

	person := &model.PersonMetrics{Person: 2, BodyMetrics: map[int]model.BodyMetric{}}

	require.NoError(t, plugin.ParseData(person))
}

func TestParseDataConnectError(t *testing.T) {
	plugin := New(testConfig())

	require.Error(t, plugin.ParseData(testPerson()))
}

func TestInitializeDataConnectError(t *testing.T) {
	plugin := New(testConfig())

	require.Error(t, plugin.InitializeData(testPerson()))
}

func newTestPlugin(t *testing.T) *MQTT {
	t.Helper()

	plugin, ok := New(testConfig()).(*MQTT)
	require.True(t, ok)

	return plugin
}

func TestSendLastMetricUnknownPerson(t *testing.T) {
	require.NoError(t, newTestPlugin(t).sendLastMetric(99))
}

func TestEnsureConnectedError(t *testing.T) {
	require.Error(t, newTestPlugin(t).ensureConnected())
}

type brokerMessage struct {
	topic    string
	payload  []byte
	retained bool
}

// fakeBroker implements just enough of MQTT 3.1.1 to accept connects and QoS 1 publishes.
type fakeBroker struct {
	listener net.Listener

	mu        sync.Mutex
	published []brokerMessage
}

func startBroker(t *testing.T) *fakeBroker {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	broker := &fakeBroker{listener: listener}

	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Logf("close listener: %v", err)
		}
	})

	go broker.serve()

	return broker
}

func (b *fakeBroker) address() string {
	return "tcp://" + b.listener.Addr().String()
}

func (b *fakeBroker) serve() {
	for {
		conn, err := b.listener.Accept()
		if err != nil {
			return
		}

		go b.handle(conn)
	}
}

func (b *fakeBroker) handle(conn net.Conn) {
	defer conn.Close()

	for {
		header, payload, err := readPacket(conn)
		if err != nil {
			return
		}

		if err := b.process(conn, header, payload); err != nil {
			return
		}
	}
}

func (b *fakeBroker) process(conn net.Conn, header byte, payload []byte) error {
	switch header >> 4 {
	case 1: // CONNECT
		_, err := conn.Write([]byte{0x20, 0x02, 0x00, 0x00})

		return err
	case 3: // PUBLISH
		return b.publish(conn, header, payload)
	case 12: // PINGREQ
		_, err := conn.Write([]byte{0xd0, 0x00})

		return err
	case 14: // DISCONNECT
		return io.EOF
	}

	return nil
}

func (b *fakeBroker) publish(conn net.Conn, header byte, payload []byte) error {
	topic, packetID, message, err := parsePublish(header, payload)
	if err != nil {
		return err
	}

	b.mu.Lock()

	b.published = append(b.published, brokerMessage{topic: topic, payload: message, retained: header&0x01 != 0})

	b.mu.Unlock()

	if packetID == nil {
		return nil
	}

	_, err = conn.Write([]byte{0x40, 0x02, packetID[0], packetID[1]})

	return err
}

func (b *fakeBroker) messages() []brokerMessage {
	b.mu.Lock()
	defer b.mu.Unlock()

	return append([]brokerMessage(nil), b.published...)
}

func readPacket(conn net.Conn) (byte, []byte, error) {
	header := make([]byte, 1)
	if _, err := io.ReadFull(conn, header); err != nil {
		return 0, nil, err
	}

	length := 0
	multiplier := 1

	for {
		part := make([]byte, 1)
		if _, err := io.ReadFull(conn, part); err != nil {
			return 0, nil, err
		}

		length += int(part[0]&0x7f) * multiplier
		if part[0]&0x80 == 0 {
			break
		}

		multiplier *= 128
	}

	payload := make([]byte, length)
	if _, err := io.ReadFull(conn, payload); err != nil {
		return 0, nil, err
	}

	return header[0], payload, nil
}

func parsePublish(header byte, payload []byte) (string, []byte, []byte, error) {
	if len(payload) < 2 {
		return "", nil, nil, io.ErrUnexpectedEOF
	}

	topicLength := int(binary.BigEndian.Uint16(payload[:2]))
	if len(payload) < 2+topicLength {
		return "", nil, nil, io.ErrUnexpectedEOF
	}

	topic := string(payload[2 : 2+topicLength])
	rest := payload[2+topicLength:]

	var packetID []byte

	if (header>>1)&0x03 > 0 {
		if len(rest) < 2 {
			return "", nil, nil, io.ErrUnexpectedEOF
		}

		packetID = rest[:2]
		rest = rest[2:]
	}

	return topic, packetID, rest, nil
}

func TestPublish(t *testing.T) {
	broker := startBroker(t)

	cfg := testConfig()
	mqttConfig := cfg.Plugins["mqtt"]
	mqttConfig.Host = broker.address()
	cfg.Plugins["mqtt"] = mqttConfig

	plugin := New(cfg)

	require.NoError(t, plugin.ParseData(testPerson()))

	messages := broker.messages()
	require.Len(t, messages, 1)
	assert.Equal(t, "homeassistant/sensor/bs410_person_2/state", messages[0].topic)
	assert.Contains(t, string(messages[0].payload), `"weight":81`)
	assert.True(t, messages[0].retained)
}

func TestAutoDiscovery(t *testing.T) {
	broker := startBroker(t)

	cfg := testConfig()
	mqttConfig := cfg.Plugins["mqtt"]
	mqttConfig.Host = broker.address()
	cfg.Plugins["mqtt"] = mqttConfig

	plugin := New(cfg)

	require.NoError(t, plugin.InitializeData(testPerson()))

	messages := broker.messages()
	require.Len(t, messages, len(measurements))

	for _, message := range messages {
		assert.Contains(t, message.topic, "homeassistant/sensor/bs410_person_2/")
		assert.Contains(t, string(message.payload), `"state_topic":"homeassistant/sensor/bs410_person_2/state"`)
		assert.True(t, message.retained)

		if strings.HasSuffix(message.topic, "/timestamp/config") {
			assert.NotContains(t, string(message.payload), `"state_class"`)
		}
	}

	// The periodic resend uses the data stored by ParseData.
	require.NoError(t, plugin.ParseData(testPerson()))

	messages = broker.messages()
	require.Len(t, messages, len(measurements)+1)

	last := messages[len(messages)-1]
	assert.Equal(t, "homeassistant/sensor/bs410_person_2/state", last.topic)
	assert.True(t, last.retained)
}
