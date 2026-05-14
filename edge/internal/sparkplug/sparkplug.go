// Package sparkplug encodes buffered samples into Sparkplug B-shaped payloads.
//
// Sparkplug B is the de-facto standard for industrial MQTT, supported natively
// by Ignition, AVEVA, and most modern SCADA systems. We use a JSON-shaped
// encoding here for clarity; production builds switch to the protobuf wire
// format via build tag `sparkplug_proto` (see sparkplug_proto.go).
//
// Topic structure:
//   spBv1.0/<group>/NBIRTH/<edge_node>         — birth certificate
//   spBv1.0/<group>/NDEATH/<edge_node>         — LWT death certificate
//   spBv1.0/<group>/DBIRTH/<edge_node>/<dev>   — device birth
//   spBv1.0/<group>/DDATA/<edge_node>/<dev>    — periodic data
//   spBv1.0/<group>/NCMD/<edge_node>           — node command (inbound)
package sparkplug

import (
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/fdi-iiot/edge/internal/buffer"
)

// Encoder builds Sparkplug B payloads and tracks the per-session sequence number.
type Encoder struct {
	namespace  string
	group      string
	edgeNodeID string
	seq        atomic.Uint64
	bdSeq      atomic.Uint64
}

// New returns an Encoder bound to the given Sparkplug identifiers.
func New(namespace, group, edgeNodeID string) *Encoder {
	if namespace == "" {
		namespace = "spBv1.0"
	}
	return &Encoder{
		namespace:  namespace,
		group:      group,
		edgeNodeID: edgeNodeID,
	}
}

// NBirth returns the topic and payload of the node birth certificate.
// Call this on each (re)connect.
func (e *Encoder) NBirth(deviceID string, sources []string) (string, []byte, error) {
	bd := e.bdSeq.Add(1) - 1
	e.seq.Store(0)
	p := payload{
		Timestamp: now(),
		Seq:       e.nextSeq(),
		BDSeq:     &bd,
		Metrics: []metric{
			{Name: "bdSeq", Type: "Int64", Value: bd},
			{Name: "Node Control/Rebirth", Type: "Boolean", Value: false},
		},
	}
	for _, s := range sources {
		p.Metrics = append(p.Metrics, metric{
			Name: "sources/" + s + "/up", Type: "Boolean", Value: true,
		})
	}
	body, err := json.Marshal(p)
	if err != nil {
		return "", nil, err
	}
	topic := fmt.Sprintf("%s/%s/NBIRTH/%s", e.namespace, e.group, e.edgeNodeID)
	return topic, body, nil
}

// NDeath returns the topic and payload of the LWT death certificate.
// MQTT clients should configure this as the will message at connect time.
func (e *Encoder) NDeath() (string, []byte, error) {
	bd := e.bdSeq.Load()
	p := payload{
		Timestamp: now(),
		Metrics:   []metric{{Name: "bdSeq", Type: "Int64", Value: bd}},
	}
	body, err := json.Marshal(p)
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("%s/%s/NDEATH/%s", e.namespace, e.group, e.edgeNodeID), body, nil
}

// DData encodes a batch of samples as a single DDATA payload.
func (e *Encoder) DData(deviceID string, samples []buffer.Sample) (string, []byte, error) {
	p := payload{
		Timestamp: now(),
		Seq:       e.nextSeq(),
		Metrics:   make([]metric, 0, len(samples)),
	}
	for _, s := range samples {
		p.Metrics = append(p.Metrics, metric{
			Name:      s.Source + "/" + s.Tag,
			Timestamp: s.Timestamp.UnixMilli(),
			Type:      typeOf(s.Value),
			Value:     s.Value,
			Quality:   s.Quality,
		})
	}
	body, err := json.Marshal(p)
	if err != nil {
		return "", nil, err
	}
	topic := fmt.Sprintf("%s/%s/DDATA/%s/%s", e.namespace, e.group, e.edgeNodeID, deviceID)
	return topic, body, nil
}

// CmdTopic is the topic the gateway should subscribe to for inbound commands.
func (e *Encoder) CmdTopic() string {
	return fmt.Sprintf("%s/%s/NCMD/%s", e.namespace, e.group, e.edgeNodeID)
}

func (e *Encoder) nextSeq() uint64 {
	// Sparkplug seq is 0..255 wrap.
	v := e.seq.Add(1) - 1
	return v % 256
}

func now() int64 { return time.Now().UnixMilli() }

type payload struct {
	Timestamp int64    `json:"timestamp"`
	Seq       uint64   `json:"seq"`
	BDSeq     *uint64  `json:"bdSeq,omitempty"`
	Metrics   []metric `json:"metrics"`
}

type metric struct {
	Name      string      `json:"name"`
	Timestamp int64       `json:"timestamp,omitempty"`
	Type      string      `json:"dataType"`
	Value     interface{} `json:"value"`
	Quality   uint32      `json:"quality,omitempty"`
}

func typeOf(v interface{}) string {
	switch v.(type) {
	case bool:
		return "Boolean"
	case int, int32, int64:
		return "Int64"
	case uint, uint32, uint64:
		return "UInt64"
	case float32:
		return "Float"
	case float64:
		return "Double"
	case string:
		return "String"
	default:
		return "String"
	}
}
