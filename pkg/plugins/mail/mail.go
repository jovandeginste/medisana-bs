// Package mail sends an email with the latest measurements of a person.
package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/model"
	"github.com/jovandeginste/medisana-bs/pkg/plugins"
	mailview "github.com/jovandeginste/medisana-bs/views/mail"
)

// mailTimeout bounds the whole SMTP conversation.
const mailTimeout = 30 * time.Second

//nolint:gochecknoinits // plugins register themselves with the registry.
func init() {
	plugins.Register("mail", New)
}

// Mail contains configuration for the Mail plugin.
type Mail struct {
	server        string
	senderName    string
	senderAddress string
	recipients    map[string]config.MailRecipient
	templateFile  string
	subject       string
	metrics       int

	log *slog.Logger
}

// New creates a Mail plugin from the application configuration.
func New(cfg config.Config) plugins.Plugin {
	c := cfg.Plugins["mail"]

	p := &Mail{
		server:        c.Server,
		senderName:    c.SenderName,
		senderAddress: c.SenderAddress,
		recipients:    c.Recipients,
		templateFile:  c.TemplateFile,
		subject:       c.Subject,
		metrics:       c.Metrics,
		log:           slog.With("plugin", "MAIL"),
	}

	p.log.Debug("Mail plugin initialized", "server", p.server, "sender", p.senderAddress,
		"template_file", p.templateFile, "recipients", len(p.recipients))

	return p
}

// Name returns the name of the plugin.
func (p *Mail) Name() string {
	return "MAIL"
}

// ParseData sends an email with the latest measurements of a person.
func (p *Mail) ParseData(person *model.PersonMetrics) error {
	p.log.Info("Parsing new data", "person_id", person.Person, "name", person.Name)

	return p.sendMail(person)
}

func (p *Mail) sendMail(person *model.PersonMetrics) error {
	recipient, ok := p.recipients[strconv.Itoa(person.Person)]
	if !ok || len(recipient.Address) == 0 {
		return fmt.Errorf("no recipients configured for person %d", person.Person)
	}

	body, err := p.render(person)
	if err != nil {
		return fmt.Errorf("render mail template: %w", err)
	}

	from := fmt.Sprintf("%q <%s>", p.senderName, p.senderAddress)

	msg := strings.Builder{}

	msg.WriteString("From: " + from + "\n")
	msg.WriteString("To: " + strings.Join(recipient.Address, ",") + "\n")
	msg.WriteString("Subject: " + p.subject + "\n")
	msg.WriteString("MIME-version: 1.0;\n")
	msg.WriteString("Content-Type: text/html; charset=\"UTF-8\";\n")
	msg.WriteString("\n")
	msg.WriteString(body)

	p.log.Info("Sending mail", "from", from, "to", recipient.Address)

	if err := p.send(recipient.Address, msg.String()); err != nil {
		return fmt.Errorf("send mail: %w", err)
	}

	p.log.Debug("Message sent", "bytes", msg.Len())

	return nil
}

// latestMetrics returns the most recent measurements of a person, annotated with their deltas.
func (p *Mail) latestMetrics(person *model.PersonMetrics) []mailview.Metric {
	metrics := person.SortedMetrics()
	if len(metrics) == 0 {
		return nil
	}

	first := max(len(metrics)-max(p.metrics, 0)-1, 0)
	previous := metrics[first]

	result := make([]mailview.Metric, 0, len(metrics)-first-1)

	for _, value := range metrics[first+1:] {
		annotations := model.BodyMetricAnnotations{
			Time:        value.ToTime(),
			DeltaWeight: value.Weight - previous.Weight,
			DeltaFat:    value.Fat - previous.Fat,
			DeltaMuscle: value.Muscle - previous.Muscle,
			DeltaBone:   value.Bone - previous.Bone,
			DeltaTbw:    value.Tbw - previous.Tbw,
			DeltaKcal:   value.Kcal - previous.Kcal,
			DeltaBmi:    value.Bmi - previous.Bmi,
		}

		result = append(result, mailview.Metric{
			Annotations: annotations,
			Body:        value,
		})

		previous = value
	}

	return result
}

// render renders the mail body with the configured template or the default view.
func (p *Mail) render(person *model.PersonMetrics) (string, error) {
	metrics := p.latestMetrics(person)

	if p.templateFile != "" {
		return parseTemplate(p.templateFile, struct {
			PersonName string
			PersonID   int
			Metrics    map[int]model.AnnotatedBodyMetric
		}{
			PersonName: person.Name,
			PersonID:   person.Person,
			Metrics:    toMap(metrics),
		})
	}

	return renderDefault(person, metrics)
}

// send delivers the message over SMTP, with a timeout so a stuck server cannot block the monitor.
func (p *Mail) send(recipients []string, message string) error {
	host, _, err := net.SplitHostPort(p.server)
	if err != nil {
		return fmt.Errorf("invalid server %q: %w", p.server, err)
	}

	conn, err := net.DialTimeout("tcp", p.server, mailTimeout)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", p.server, err)
	}
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(mailTimeout)); err != nil {
		return fmt.Errorf("set deadline: %w", err)
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("create SMTP client: %w", err)
	}
	defer client.Close()

	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("start TLS: %w", err)
		}
	}

	if err := client.Mail(p.senderAddress); err != nil {
		return fmt.Errorf("set sender: %w", err)
	}

	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return fmt.Errorf("add recipient %s: %w", recipient, err)
		}
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("start mail body: %w", err)
	}

	if _, err := writer.Write([]byte(message)); err != nil {
		return fmt.Errorf("write mail body: %w", err)
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("close mail body: %w", err)
	}

	if err := client.Quit(); err != nil {
		return fmt.Errorf("quit SMTP session: %w", err)
	}

	return nil
}

func toMap(metrics []mailview.Metric) map[int]model.AnnotatedBodyMetric {
	result := make(map[int]model.AnnotatedBodyMetric, len(metrics))

	for _, metric := range metrics {
		result[metric.Body.Timestamp] = model.AnnotatedBodyMetric{
			Annotations: metric.Annotations,
			BodyMetric:  metric.Body,
		}
	}

	return result
}

func renderDefault(person *model.PersonMetrics, metrics []mailview.Metric) (string, error) {
	var buf bytes.Buffer

	data := mailview.Data{
		PersonName: person.Name,
		PersonID:   person.Person,
		Metrics:    metrics,
	}

	if err := mailview.Default(data).Render(context.Background(), &buf); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func parseTemplate(templateFileName string, data any) (string, error) {
	t, err := template.ParseFiles(templateFileName)
	if err != nil {
		return "", err
	}

	buf := new(bytes.Buffer)
	if err := t.Execute(buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

// InitializeData does nothing for the Mail plugin.
func (p *Mail) InitializeData(_ *model.PersonMetrics) error {
	return nil
}
