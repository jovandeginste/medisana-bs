package mail

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/model"
)

const testSender = "scale@example.com"

func testPerson() *model.PersonMetrics {
	person := &model.PersonMetrics{
		Person:      2,
		Name:        "Jo",
		BodyMetrics: map[int]model.BodyMetric{},
	}

	for i, weight := range []float32{81, 80.5, 80, 79.5} {
		timestamp := 100 * (i + 1)
		person.BodyMetrics[timestamp] = model.BodyMetric{
			Timestamp: timestamp,
			Weight:    weight,
			Fat:       20 + float32(i),
		}
	}

	return person
}

func TestLatestMetrics(t *testing.T) {
	plugin := &Mail{metrics: 2}

	metrics := plugin.latestMetrics(testPerson())

	require.Len(t, metrics, 2)
	assert.Equal(t, 300, metrics[0].Body.Timestamp)
	assert.Equal(t, 400, metrics[1].Body.Timestamp)

	// Deltas are calculated against the metric before the window.
	assert.InDelta(t, 0.5, -metrics[0].Annotations.DeltaWeight, 0.001)
	assert.InDelta(t, 1, metrics[0].Annotations.DeltaFat, 0.001)
}

func TestLatestMetricsNegativeWindow(t *testing.T) {
	plugin := &Mail{metrics: -1}

	// A negative window must not panic; it simply shows nothing.
	assert.Empty(t, plugin.latestMetrics(testPerson()))
}

func TestLatestMetricsEmpty(t *testing.T) {
	plugin := &Mail{metrics: 5}

	assert.Empty(t, plugin.latestMetrics(&model.PersonMetrics{BodyMetrics: map[int]model.BodyMetric{}}))
}

func TestSend(t *testing.T) {
	plugin := &Mail{
		server:        startFakeSMTP(t),
		senderAddress: testSender,
	}

	require.NoError(t, plugin.send([]string{"a@example.com", "b@example.com"}, "Subject: test\r\n\r\nbody"))
}

func startFakeSMTP(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Logf("close listener: %v", err)
		}
	})

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go serveSMTP(conn)
		}
	}()

	return listener.Addr().String()
}

func serveSMTP(conn net.Conn) {
	defer conn.Close()

	reader := bufio.NewReader(conn)

	fmt.Fprint(conn, "220 localhost ESMTP\r\n")

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}

		switch {
		case strings.HasPrefix(line, "EHLO"):
			fmt.Fprint(conn, "250-localhost\r\n250 OK\r\n")
		case strings.HasPrefix(line, "MAIL"), strings.HasPrefix(line, "RCPT"):
			fmt.Fprint(conn, "250 OK\r\n")
		case strings.HasPrefix(line, "DATA"):
			fmt.Fprint(conn, "354 Go ahead\r\n")

			if !readSMTPBody(reader) {
				return
			}

			fmt.Fprint(conn, "250 OK\r\n")
		case strings.HasPrefix(line, "QUIT"):
			fmt.Fprint(conn, "221 Bye\r\n")

			return
		}
	}
}

func readSMTPBody(reader *bufio.Reader) bool {
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return false
		}

		if line == ".\r\n" {
			return true
		}
	}
}

func TestSendInvalidServer(t *testing.T) {
	plugin := &Mail{server: "localhost", senderAddress: testSender}

	require.Error(t, plugin.send([]string{"a@example.com"}, "body"))
}

func TestRenderDefault(t *testing.T) {
	plugin := &Mail{metrics: 2}

	body, err := plugin.render(testPerson())
	require.NoError(t, err)

	assert.Contains(t, body, "Jo")
	assert.Contains(t, body, "79.5")
	assert.Contains(t, body, "https://scale.dwarfy.be/?p=2")
}

func TestSendMailWithoutRecipients(t *testing.T) {
	plugin := New(config.Config{})

	err := plugin.ParseData(testPerson())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no recipients configured")
}

func testMailConfig(server string) config.Config {
	return config.Config{
		Plugins: map[string]config.PluginConfig{
			"mail": {
				Server:        server,
				SenderName:    "Scale",
				SenderAddress: testSender,
				Subject:       "Test",
				Metrics:       2,
				Recipients: map[string]config.MailRecipient{
					"2": {Address: []string{"jo@example.com"}},
				},
			},
		},
	}
}

func TestParseDataSendsMail(t *testing.T) {
	plugin := New(testMailConfig(startFakeSMTP(t)))

	require.NoError(t, plugin.ParseData(testPerson()))
	assert.Equal(t, "MAIL", plugin.Name())
}

func TestParseDataCustomTemplate(t *testing.T) {
	templateFile := filepath.Join(t.TempDir(), "mail.html")
	require.NoError(t, os.WriteFile(templateFile,
		[]byte("{{ .PersonName }} has {{ len .Metrics }} metrics for {{ .PersonID }}"), 0o600))

	cfg := testMailConfig(startFakeSMTP(t))
	mailConfig := cfg.Plugins["mail"]
	mailConfig.TemplateFile = templateFile
	cfg.Plugins["mail"] = mailConfig

	plugin := New(cfg)

	require.NoError(t, plugin.ParseData(testPerson()))
}

func TestParseDataTemplateError(t *testing.T) {
	cfg := testMailConfig(startFakeSMTP(t))
	mailConfig := cfg.Plugins["mail"]
	mailConfig.TemplateFile = filepath.Join(t.TempDir(), "missing.html")
	cfg.Plugins["mail"] = mailConfig

	plugin := New(cfg)

	require.Error(t, plugin.ParseData(testPerson()))
}

func TestParseDataNoMetrics(t *testing.T) {
	plugin := New(testMailConfig(startFakeSMTP(t)))

	person := &model.PersonMetrics{Person: 2, Name: "Jo", BodyMetrics: map[int]model.BodyMetric{}}

	require.NoError(t, plugin.ParseData(person))
}

func TestParseDataSendError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	addr := listener.Addr().String()
	require.NoError(t, listener.Close())

	plugin := New(testMailConfig(addr))

	require.Error(t, plugin.ParseData(testPerson()))
}

func TestInitializeData(t *testing.T) {
	plugin := New(testMailConfig("127.0.0.1:25"))

	require.NoError(t, plugin.InitializeData(testPerson()))
}
