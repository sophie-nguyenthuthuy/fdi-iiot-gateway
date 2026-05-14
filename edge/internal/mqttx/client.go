// Package mqttx wraps the Paho MQTT 5 client with the conventions we use
// everywhere: mTLS, persistent session, LWT, exponential reconnect backoff,
// and a channel-based publish API that drains the buffer in batches.
package mqttx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"sync/atomic"
	"time"

	paho "github.com/eclipse/paho.golang/paho"
	"github.com/rs/zerolog"

	"github.com/fdi-iiot/edge/internal/config"
)

// Client is a thin façade over paho.Client with reconnect logic.
type Client struct {
	cfg       config.MQTT
	log       zerolog.Logger
	clientID  string
	willTopic string
	willBody  []byte
	connected atomic.Bool

	c     *paho.Client
	onCmd func(topic string, payload []byte)
}

// New constructs a client. willTopic/willBody are the Sparkplug NDEATH
// certificate set as the Last Will message — the broker publishes it for us
// if our TCP connection drops without a clean DISCONNECT.
func New(cfg config.MQTT, log zerolog.Logger, willTopic string, willBody []byte) *Client {
	return &Client{
		cfg:       cfg,
		log:       log.With().Str("component", "mqtt").Logger(),
		clientID:  cfg.ClientID,
		willTopic: willTopic,
		willBody:  willBody,
	}
}

// OnCommand registers a callback for inbound NCMD topics. Must be called
// before Connect.
func (c *Client) OnCommand(fn func(topic string, payload []byte)) { c.onCmd = fn }

// Connect opens the MQTT connection and returns when CONNACK is received.
// The caller should run RunReconnect in a goroutine to keep the link healthy.
func (c *Client) Connect(ctx context.Context) error {
	conn, err := c.dial(ctx)
	if err != nil {
		return err
	}
	cli := paho.NewClient(paho.ClientConfig{
		Conn:     conn,
		ClientID: c.clientID,
		OnPublishReceived: []func(paho.PublishReceived) (bool, error){
			func(p paho.PublishReceived) (bool, error) {
				if c.onCmd != nil {
					c.onCmd(p.Packet.Topic, p.Packet.Payload)
				}
				return true, nil
			},
		},
		OnServerDisconnect: func(d *paho.Disconnect) {
			c.connected.Store(false)
			c.log.Warn().Uint8("reason", d.ReasonCode).Msg("server disconnect")
		},
	})

	cp := &paho.Connect{
		ClientID:   c.clientID,
		KeepAlive:  uint16(c.cfg.Keepalive.Seconds()),
		CleanStart: c.cfg.CleanSession,
	}
	if c.willTopic != "" {
		cp.WillMessage = &paho.WillMessage{
			Retain:  false,
			QoS:     byte(c.cfg.QoS),
			Topic:   c.willTopic,
			Payload: c.willBody,
		}
	}
	ack, err := cli.Connect(ctx, cp)
	if err != nil {
		return fmt.Errorf("mqtt connect: %w", err)
	}
	if ack.ReasonCode != 0 {
		return fmt.Errorf("mqtt connect refused: code=%d %s", ack.ReasonCode, ack.Properties.ReasonString)
	}
	c.c = cli
	c.connected.Store(true)
	c.log.Info().Str("broker", c.cfg.Broker).Msg("mqtt connected")
	return nil
}

// Subscribe subscribes to the given topic at QoS 1.
func (c *Client) Subscribe(ctx context.Context, topic string) error {
	if c.c == nil {
		return errors.New("mqtt: not connected")
	}
	_, err := c.c.Subscribe(ctx, &paho.Subscribe{
		Subscriptions: []paho.SubscribeOptions{{Topic: topic, QoS: 1}},
	})
	return err
}

// Publish sends one payload. Returns the broker's PUBACK reason code.
func (c *Client) Publish(ctx context.Context, topic string, body []byte) error {
	if c.c == nil || !c.connected.Load() {
		return ErrNotConnected
	}
	_, err := c.c.Publish(ctx, &paho.Publish{
		Topic:   topic,
		Payload: body,
		QoS:     byte(c.cfg.QoS),
		Retain:  false,
	})
	return err
}

// Connected reports the current connection state.
func (c *Client) Connected() bool { return c.connected.Load() }

// Disconnect cleanly closes the session.
func (c *Client) Disconnect(ctx context.Context) error {
	if c.c == nil {
		return nil
	}
	c.connected.Store(false)
	return c.c.Disconnect(&paho.Disconnect{ReasonCode: 0})
}

// RunReconnect blocks until ctx is cancelled, re-establishing the connection
// after a disconnect with exponential backoff (capped at 60s). On reconnect
// the optional onReconnect hook is called so the caller can republish NBIRTH.
func (c *Client) RunReconnect(ctx context.Context, onReconnect func() error) {
	const maxBackoff = 60 * time.Second
	backoff := time.Second
	for {
		if c.connected.Load() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
				continue
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if err := c.Connect(ctx); err != nil {
			c.log.Warn().Err(err).Dur("retry_in", backoff).Msg("reconnect failed")
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			continue
		}
		backoff = time.Second
		if onReconnect != nil {
			if err := onReconnect(); err != nil {
				c.log.Error().Err(err).Msg("onReconnect hook failed")
			}
		}
	}
}

func (c *Client) dial(ctx context.Context) (net.Conn, error) {
	u, err := url.Parse(c.cfg.Broker)
	if err != nil {
		return nil, fmt.Errorf("parse broker url: %w", err)
	}
	host := u.Host

	d := net.Dialer{Timeout: 10 * time.Second}
	switch u.Scheme {
	case "tcp", "mqtt":
		return d.DialContext(ctx, "tcp", host)
	case "ssl", "mqtts", "tls":
		tc, err := c.tlsConfig()
		if err != nil {
			return nil, err
		}
		td := &tls.Dialer{NetDialer: &d, Config: tc}
		return td.DialContext(ctx, "tcp", host)
	default:
		return nil, fmt.Errorf("unsupported mqtt scheme %q", u.Scheme)
	}
}

func (c *Client) tlsConfig() (*tls.Config, error) {
	if c.cfg.TLS.Insecure {
		return &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}, nil
	}
	if c.cfg.TLS.CertFile == "" || c.cfg.TLS.KeyFile == "" {
		return nil, errors.New("mqtt: client cert/key required for TLS")
	}
	cert, err := tls.LoadX509KeyPair(c.cfg.TLS.CertFile, c.cfg.TLS.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("load client cert: %w", err)
	}
	pool := x509.NewCertPool()
	if c.cfg.TLS.CAFile != "" {
		pem, err := os.ReadFile(c.cfg.TLS.CAFile)
		if err != nil {
			return nil, fmt.Errorf("read ca: %w", err)
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("ca file contained no usable certs")
		}
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      pool,
		ServerName:   c.cfg.TLS.ServerName,
		MinVersion:   tls.VersionTLS12,
	}, nil
}

// ErrNotConnected indicates the publisher tried to write while the link was down.
var ErrNotConnected = errors.New("mqtt: not connected")
