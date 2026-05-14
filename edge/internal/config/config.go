// Package config loads and validates the edge gateway configuration.
//
// Layering rules (last wins): file → env vars (FDI_*) → safe runtime overrides
// from cloud commands. Runtime overrides are applied by the manager and never
// touch this package — keep config loading hermetic and easy to unit-test.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the top-level configuration.
type Config struct {
	Gateway   GatewayInfo    `yaml:"gateway"`
	Logging   Logging        `yaml:"logging"`
	Buffer    Buffer         `yaml:"buffer"`
	MQTT      MQTT           `yaml:"mqtt"`
	Sparkplug Sparkplug      `yaml:"sparkplug"`
	Sources   []Source       `yaml:"sources"`
	Health    HealthReport   `yaml:"health"`
	Commands  CommandChannel `yaml:"commands"`
}

type GatewayInfo struct {
	ID     string `yaml:"id"`
	Tenant string `yaml:"tenant"`
	Site   string `yaml:"site"`
	Line   string `yaml:"line"`
}

type Logging struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

type Buffer struct {
	Path          string        `yaml:"path"`
	MaxSizeMB     int           `yaml:"max_size_mb"`
	MaxAge        time.Duration `yaml:"max_age"`
	FlushInterval time.Duration `yaml:"flush_interval"`
}

type MQTT struct {
	Broker       string        `yaml:"broker"`
	ClientID     string        `yaml:"client_id"`
	Keepalive    time.Duration `yaml:"keepalive"`
	QoS          int           `yaml:"qos"`
	CleanSession bool          `yaml:"clean_session"`
	TLS          TLS           `yaml:"tls"`
}

type TLS struct {
	CAFile     string `yaml:"ca_file"`
	CertFile   string `yaml:"cert_file"`
	KeyFile    string `yaml:"key_file"`
	ServerName string `yaml:"server_name"`
	Insecure   bool   `yaml:"insecure"` // dev only
}

type Sparkplug struct {
	Namespace          string `yaml:"namespace"`
	GroupID            string `yaml:"group_id"`
	EdgeNodeID         string `yaml:"edge_node_id"`
	RebirthOnReconnect bool   `yaml:"rebirth_on_reconnect"`
}

type Source struct {
	Kind           string        `yaml:"kind"` // "opcua" | "modbus-tcp" | "modbus-rtu"
	Name           string        `yaml:"name"`
	Endpoint       string        `yaml:"endpoint"`
	SecurityPolicy string        `yaml:"security_policy,omitempty"`
	SecurityMode   string        `yaml:"security_mode,omitempty"`
	Username       string        `yaml:"username,omitempty"`
	Password       string        `yaml:"password,omitempty"`
	PollInterval   time.Duration `yaml:"poll_interval"`
	Nodes          []NodeConfig  `yaml:"nodes,omitempty"`
	Registers      []RegConfig   `yaml:"registers,omitempty"`
}

type NodeConfig struct {
	ID       string  `yaml:"id"`
	Alias    string  `yaml:"alias"`
	Deadband float64 `yaml:"deadband"`
}

type RegConfig struct {
	Address  uint16 `yaml:"address"`
	Quantity uint16 `yaml:"quantity"`
	Type     string `yaml:"type"` // "uint16" | "int16" | "uint32" | "float32" | "bool"
	UnitID   uint8  `yaml:"unit_id"`
	Alias    string `yaml:"alias"`
}

type HealthReport struct {
	Interval time.Duration `yaml:"interval"`
	Topic    string        `yaml:"topic"`
}

type CommandChannel struct {
	Topic         string `yaml:"topic"`
	SigningPubkey string `yaml:"signing_pubkey"`
}

// Load reads the config at path, applies env overrides, and validates.
func Load(path string) (*Config, error) {
	if path == "" {
		path = "/etc/fdi/gateway.yaml"
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	cfg := defaults()
	if err := yaml.Unmarshal(raw, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	applyEnvOverrides(cfg)

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	return cfg, nil
}

func defaults() *Config {
	return &Config{
		Logging: Logging{Level: "info", Format: "json"},
		Buffer: Buffer{
			Path:          "/var/lib/fdi/buffer/queue.bolt",
			MaxSizeMB:     1024,
			MaxAge:        72 * time.Hour,
			FlushInterval: time.Second,
		},
		MQTT: MQTT{
			Keepalive:    30 * time.Second,
			QoS:          1,
			CleanSession: false,
		},
		Sparkplug: Sparkplug{
			Namespace:          "spBv1.0",
			RebirthOnReconnect: true,
		},
		Health: HealthReport{Interval: 30 * time.Second},
	}
}

func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("FDI_LOG_LEVEL"); v != "" {
		cfg.Logging.Level = v
	}
	if v := os.Getenv("FDI_MQTT_BROKER"); v != "" {
		cfg.MQTT.Broker = v
	}
	if v := os.Getenv("FDI_GATEWAY_ID"); v != "" {
		cfg.Gateway.ID = v
	}
	if v := os.Getenv("FDI_TENANT"); v != "" {
		cfg.Gateway.Tenant = v
	}
}

// Validate enforces invariants that must hold for the gateway to start safely.
func (c *Config) Validate() error {
	var errs []string

	if c.Gateway.ID == "" {
		errs = append(errs, "gateway.id is required")
	}
	if c.Gateway.Tenant == "" {
		errs = append(errs, "gateway.tenant is required")
	}
	if c.MQTT.Broker == "" {
		errs = append(errs, "mqtt.broker is required")
	}
	if c.MQTT.QoS < 0 || c.MQTT.QoS > 2 {
		errs = append(errs, "mqtt.qos must be 0, 1, or 2")
	}
	if len(c.Sources) == 0 {
		errs = append(errs, "at least one source must be configured")
	}
	for i, s := range c.Sources {
		if s.Name == "" {
			errs = append(errs, fmt.Sprintf("sources[%d].name is required", i))
		}
		if s.Endpoint == "" {
			errs = append(errs, fmt.Sprintf("sources[%d].endpoint is required", i))
		}
		if s.PollInterval <= 0 {
			errs = append(errs, fmt.Sprintf("sources[%d].poll_interval must be > 0", i))
		}
		switch s.Kind {
		case "opcua":
			if len(s.Nodes) == 0 {
				errs = append(errs, fmt.Sprintf("sources[%d]: opcua requires nodes", i))
			}
		case "modbus-tcp", "modbus-rtu":
			if len(s.Registers) == 0 {
				errs = append(errs, fmt.Sprintf("sources[%d]: modbus requires registers", i))
			}
		default:
			errs = append(errs, fmt.Sprintf("sources[%d].kind %q is not supported", i, s.Kind))
		}
	}
	if !c.MQTT.TLS.Insecure && c.MQTT.TLS.CertFile == "" {
		errs = append(errs, "mqtt.tls.cert_file is required (or set mqtt.tls.insecure: true for dev)")
	}

	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}
