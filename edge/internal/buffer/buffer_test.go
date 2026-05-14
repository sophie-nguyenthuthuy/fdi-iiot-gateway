package buffer

import (
	"path/filepath"
	"testing"
	"time"
)

func newBuf(t *testing.T, maxAge time.Duration) *Buffer {
	t.Helper()
	p := filepath.Join(t.TempDir(), "q.bolt")
	b, err := Open(p, maxAge)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

func TestAppendPeekAck(t *testing.T) {
	b := newBuf(t, 0)
	samples := []Sample{
		{Source: "s", Tag: "a", Value: 1.0, Timestamp: time.Now(), Quality: 192},
		{Source: "s", Tag: "b", Value: 2.0, Timestamp: time.Now(), Quality: 192},
	}
	if _, err := b.Append(samples); err != nil {
		t.Fatal(err)
	}
	keys, got, err := b.Peek(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("peek: got %d want 2", len(got))
	}
	if err := b.Ack(keys); err != nil {
		t.Fatal(err)
	}
	d, _ := b.Depth()
	if d != 0 {
		t.Errorf("depth after ack = %d", d)
	}
}

func TestFIFOOrdering(t *testing.T) {
	b := newBuf(t, 0)
	for i := 0; i < 5; i++ {
		b.Append([]Sample{{Tag: string(rune('a' + i)), Timestamp: time.Now()}})
	}
	_, got, _ := b.Peek(10)
	for i, s := range got {
		want := string(rune('a' + i))
		if s.Tag != want {
			t.Errorf("position %d: got %q want %q", i, s.Tag, want)
		}
	}
}

func TestVacuum(t *testing.T) {
	b := newBuf(t, 100*time.Millisecond)
	old := time.Now().Add(-time.Hour)
	b.Append([]Sample{{Tag: "stale", Timestamp: old}})
	b.Append([]Sample{{Tag: "fresh", Timestamp: time.Now()}})

	dropped, err := b.Vacuum()
	if err != nil {
		t.Fatal(err)
	}
	if dropped != 1 {
		t.Errorf("dropped = %d want 1", dropped)
	}
	_, got, _ := b.Peek(10)
	if len(got) != 1 || got[0].Tag != "fresh" {
		t.Errorf("unexpected remaining: %+v", got)
	}
}

func TestPersistence(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "q.bolt")

	b1, err := Open(p, 0)
	if err != nil {
		t.Fatal(err)
	}
	b1.Append([]Sample{{Tag: "x", Timestamp: time.Now()}})
	_ = b1.Close()

	b2, err := Open(p, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer b2.Close()
	d, _ := b2.Depth()
	if d != 1 {
		t.Errorf("depth after reopen = %d want 1", d)
	}
}
