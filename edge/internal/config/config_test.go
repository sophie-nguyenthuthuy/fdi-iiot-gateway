package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validYAML = `
gateway:
  id: gw-test-1
  tenant: testco
  site: site-a
mqtt:
  broker: ssl://broker.example:8883
  client_id: gw-test-1
  qos: 1
  tls:
    cert_file: /tmp/cert.pem
    key_file: /tmp/cert.key
    ca_file: /tmp/ca.pem
sources:
  - kind: opcua
    name: plc-1
    endpoint: opc.tcp://plc:4840
    poll_interval: 1s
    nodes:
      - id: "ns=2;s=Tag"
        alias: tag1
`

func writeTemp(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "gw.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoad_Valid(t *testing.T) {
	p := writeTemp(t, validYAML)
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Gateway.ID != "gw-test-1" {
		t.Errorf("gateway.id = %q", cfg.Gateway.ID)
	}
	if cfg.MQTT.QoS != 1 {
		t.Errorf("default QoS not preserved: %d", cfg.MQTT.QoS)
	}
}

func TestLoad_EnvOverride(t *testing.T) {
	p := writeTemp(t, validYAML)
	t.Setenv("FDI_LOG_LEVEL", "trace")
	t.Setenv("FDI_MQTT_BROKER", "ssl://override:8883")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Logging.Level != "trace" {
		t.Errorf("log level override failed: %q", cfg.Logging.Level)
	}
	if cfg.MQTT.Broker != "ssl://override:8883" {
		t.Errorf("broker override failed: %q", cfg.MQTT.Broker)
	}
}

func TestValidate_Errors(t *testing.T) {
	cases := map[string]string{
		"missing gateway id":   strings.Replace(validYAML, "id: gw-test-1", "id: \"\"", 1),
		"missing tenant":       strings.Replace(validYAML, "tenant: testco", "tenant: \"\"", 1),
		"missing broker":       strings.Replace(validYAML, "broker: ssl://broker.example:8883", "broker: \"\"", 1),
		"invalid qos":          strings.Replace(validYAML, "qos: 1", "qos: 5", 1),
		"missing nodes":        strings.Replace(validYAML, "  nodes:\n      - id: \"ns=2;s=Tag\"\n        alias: tag1", "  nodes: []", 1),
		"unsupported kind":     strings.Replace(validYAML, "kind: opcua", "kind: bacnet", 1),
		"missing poll":         strings.Replace(validYAML, "poll_interval: 1s", "poll_interval: 0s", 1),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			p := writeTemp(t, body)
			if _, err := Load(p); err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}
