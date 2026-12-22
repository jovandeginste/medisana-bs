//go:build tinygo

package main

import (
	_ "embed"
	"machine"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/soypat/lneto/http/httphi"
	linkpkg "tinygo.org/x/espradio/netlink"
)

//go:embed portal.html
var portalHTML string

var (
	portalMux  httphi.MuxSlice
	portalLock sync.Mutex

	activeConfig Config
	portalStore  *storage
	portalStatus struct {
		Mode string
		IP   string
	}
)

const savedHTML = `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="refresh" content="5;url=/"><title>Saved</title></head><body style="font-family:system-ui,sans-serif;max-width:34rem;margin:3rem auto;padding:0 1rem"><h1>Saved</h1><p>Configuration saved. The device is rebooting and will join your WiFi network.</p><p>If it cannot connect, it falls back to the <code>medisana-bs-setup</code> access point.</p></body></html>`

func servePortal(link *linkpkg.Esplink, mode, ip string) {
	portalStatus.Mode = mode
	portalStatus.IP = ip

	portalMux.Handle("GET /", handlePortalIndex)
	portalMux.Handle("POST /save", handlePortalSave)
	portalMux.Handle("GET /favicon.ico", func(exch *httphi.Exchange) {
		exch.Respond(httphi.StatusNoContent, "", nil)
	})

	// One worker and one connection keeps the router's heap use small enough
	// for classic ESP32 (~88KB Go heap after reservations).
	var router httphi.Router
	cfg := httphi.DefaultRouterConfig(1, 2048, portalMux.MaxPathValues())
	if err := router.Configure(&portalMux, cfg); err != nil {
		println("portal router configuration failed:", err.Error())

		return
	}

	go func() {
		if err := link.ListenAndServe(&router, 80); err != nil {
			println("portal server stopped:", err.Error())
		}
	}()
}

func handlePortalIndex(exch *httphi.Exchange) {
	page := renderPortal(activeConfig, portalStatus.Mode, portalStatus.IP, "")
	_ = exch.RespondString(httphi.StatusOK, "text/html; charset=utf-8", page)
}

func handlePortalSave(exch *httphi.Exchange) {
	length, present, err := exch.RequestContentLength()
	if err != nil || !present || length < 0 || length > maxFormBytes {
		respondPortalError(exch, httphi.StatusRequestEntityTooLarge, "Request body is missing or too large")

		return
	}

	body := make([]byte, int(length))
	total := 0

	for total < len(body) {
		n, readErr := exch.ReadBody(body[total:])
		if n > 0 {
			total += n
		}

		if readErr != nil || n == 0 {
			break
		}
	}

	if total != len(body) {
		respondPortalError(exch, httphi.StatusBadRequest, "Request body was truncated")

		return
	}

	cfg, err := ParsePortalForm(activeConfig, body)
	if err != nil {
		respondPortalError(exch, httphi.StatusBadRequest, err.Error())

		return
	}

	portalLock.Lock()
	defer portalLock.Unlock()

	if err := portalStore.saveConfig(cfg); err != nil {
		respondPortalError(exch, httphi.StatusInternalServerError, "Could not save configuration: "+err.Error())

		return
	}

	if err := portalStore.setForceAP(false); err != nil {
		println("could not clear force-AP marker:", err.Error())
	}

	_ = exch.RespondString(httphi.StatusOK, "text/html; charset=utf-8", savedHTML)

	go func() {
		time.Sleep(1500 * time.Millisecond)
		machine.CPUReset()
	}()
}

func respondPortalError(exch *httphi.Exchange, status int, message string) {
	page := renderPortal(activeConfig, portalStatus.Mode, portalStatus.IP, message)
	_ = exch.RespondString(status, "text/html; charset=utf-8", page)
}

func renderPortal(cfg Config, mode, ip, message string) string {
	var b strings.Builder
	b.Grow(len(portalHTML) + 256)

	tmpl := portalHTML
	for {
		start := strings.Index(tmpl, "{{")
		if start < 0 {
			b.WriteString(tmpl)

			break
		}

		b.WriteString(tmpl[:start])

		rest := tmpl[start+2:]
		end := strings.Index(rest, "}}")
		if end < 0 {
			b.WriteString(tmpl[start:])

			break
		}

		token := rest[:end]
		if value, ok := portalToken(cfg, mode, ip, message, token); ok {
			b.WriteString(escapeHTML(value))
		} else {
			b.WriteString("{{")
			b.WriteString(token)
			b.WriteString("}}")
		}

		tmpl = rest[end+2:]
	}

	return b.String()
}

func portalToken(cfg Config, mode, ip, message, token string) (string, bool) {
	switch token {
	case "mode":
		return mode, true
	case "ip":
		return ip, true
	case "message":
		return message, true
	case "wifiSSID":
		return cfg.WiFiSSID, true
	case "wifiPassword":
		return cfg.WiFiPassword, true
	case "device":
		return cfg.Device, true
	case "deviceID":
		return cfg.DeviceID, true
	case "timeOffset":
		return strconv.FormatInt(cfg.TimeOffset, 10), true
	case "mqttHost":
		return cfg.MQTTHost, true
	case "mqttUsername":
		return cfg.MQTTUsername, true
	case "mqttPassword":
		return cfg.MQTTPassword, true
	case "ntpHost":
		return cfg.NTPHost, true
	}

	if len(token) == len("personN") && strings.HasPrefix(token, "person") {
		id := int(token[len("person")] - '0')
		if id >= 1 && id <= maxPersonID {
			return cfg.People[id-1], true
		}
	}

	return "", false
}
