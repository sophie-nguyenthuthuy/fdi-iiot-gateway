// Package buffer is the gateway's store-and-forward queue.
//
// We use BoltDB (single-file, no daemon, fsync-on-commit) because the gateway
// runs on industrial PCs with eMMC where filesystem corruption from power-loss
// is a real concern. BoltDB's COW pages give us atomic commits without WAL
// management overhead.
//
// Concurrency: one writer at a time, one reader (the publisher). The mutex
// makes this explicit; bbolt itself would serialize anyway.
package buffer

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	bolt "go.etcd.io/bbolt"
)

var bucketSamples = []byte("samples")

// Sample is one tag reading awaiting publish.
type Sample struct {
	Source    string      `json:"src"`
	Tag       string      `json:"tag"`
	Value     interface{} `json:"v"`
	Timestamp time.Time   `json:"ts"`
	Quality   uint32      `json:"q"`
}

// Buffer is a durable FIFO. Items are keyed by a monotonically-increasing
// 64-bit big-endian sequence number so range scans replay in insertion order.
type Buffer struct {
	db     *bolt.DB
	mu     sync.Mutex
	closed bool
	maxAge time.Duration
}

// Open creates or opens the queue file at path. The file is fsync'd on each
// commit; the caller controls batch size by writing many samples per Tx.
func Open(path string, maxAge time.Duration) (*Buffer, error) {
	db, err := bolt.Open(path, 0o600, &bolt.Options{
		Timeout: 5 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("open bolt: %w", err)
	}
	if err := db.Update(func(tx *bolt.Tx) error {
		_, e := tx.CreateBucketIfNotExists(bucketSamples)
		return e
	}); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Buffer{db: db, maxAge: maxAge}, nil
}

// Close flushes and closes the underlying database.
func (b *Buffer) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	b.closed = true
	return b.db.Close()
}

// Append writes a batch of samples atomically. Returns the highest key written.
func (b *Buffer) Append(samples []Sample) (uint64, error) {
	if len(samples) == 0 {
		return 0, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	var lastKey uint64
	err := b.db.Update(func(tx *bolt.Tx) error {
		bkt := tx.Bucket(bucketSamples)
		for _, s := range samples {
			seq, err := bkt.NextSequence()
			if err != nil {
				return err
			}
			payload, err := json.Marshal(s)
			if err != nil {
				return err
			}
			if err := bkt.Put(itob(seq), payload); err != nil {
				return err
			}
			lastKey = seq
		}
		return nil
	})
	return lastKey, err
}

// Peek returns up to n samples from the head of the queue without removing
// them. The returned keys must be passed to Ack to delete them after a
// successful publish.
func (b *Buffer) Peek(n int) (keys []uint64, samples []Sample, err error) {
	if n <= 0 {
		return nil, nil, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	err = b.db.View(func(tx *bolt.Tx) error {
		c := tx.Bucket(bucketSamples).Cursor()
		k, v := c.First()
		for ; k != nil && len(samples) < n; k, v = c.Next() {
			var s Sample
			if err := json.Unmarshal(v, &s); err != nil {
				// corrupt entry — collect the key so Ack can delete it
				keys = append(keys, btoi(k))
				continue
			}
			keys = append(keys, btoi(k))
			samples = append(samples, s)
		}
		return nil
	})
	return
}

// Ack deletes the given keys. Call after the publish is confirmed by the broker.
func (b *Buffer) Ack(keys []uint64) error {
	if len(keys) == 0 {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.db.Update(func(tx *bolt.Tx) error {
		bkt := tx.Bucket(bucketSamples)
		for _, k := range keys {
			if err := bkt.Delete(itob(k)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Depth returns the approximate number of samples currently buffered.
func (b *Buffer) Depth() (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var n int
	err := b.db.View(func(tx *bolt.Tx) error {
		n = tx.Bucket(bucketSamples).Stats().KeyN
		return nil
	})
	return n, err
}

// OldestAge returns the wall-clock age of the oldest buffered sample.
// Returns 0 if the buffer is empty.
func (b *Buffer) OldestAge() (time.Duration, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var age time.Duration
	err := b.db.View(func(tx *bolt.Tx) error {
		_, v := tx.Bucket(bucketSamples).Cursor().First()
		if v == nil {
			return nil
		}
		var s Sample
		if err := json.Unmarshal(v, &s); err != nil {
			return nil
		}
		age = time.Since(s.Timestamp)
		return nil
	})
	return age, err
}

// Vacuum drops samples older than maxAge. Returns the number of dropped items.
// Caller should run this periodically (eg. every minute) to keep disk bounded.
func (b *Buffer) Vacuum() (int, error) {
	if b.maxAge <= 0 {
		return 0, nil
	}
	cutoff := time.Now().Add(-b.maxAge)
	b.mu.Lock()
	defer b.mu.Unlock()

	var dropped int
	err := b.db.Update(func(tx *bolt.Tx) error {
		c := tx.Bucket(bucketSamples).Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			var s Sample
			if err := json.Unmarshal(v, &s); err != nil {
				_ = c.Delete()
				dropped++
				continue
			}
			if s.Timestamp.Before(cutoff) {
				_ = c.Delete()
				dropped++
				continue
			}
			// Samples are appended in time order, so first non-stale one
			// means the rest are fresh.
			return nil
		}
		return nil
	})
	return dropped, err
}

func itob(v uint64) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, v)
	return b
}

func btoi(b []byte) uint64 {
	if len(b) != 8 {
		return 0
	}
	return binary.BigEndian.Uint64(b)
}

// ErrClosed is returned when an operation is attempted on a closed buffer.
var ErrClosed = errors.New("buffer: closed")
