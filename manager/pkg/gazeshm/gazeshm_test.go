package gazeshm

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriterAndReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gaze")
	if Read(path).Found {
		t.Fatal("a missing file was found")
	}
	w, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if p := Read(path); !p.Found || p.Valid {
		t.Fatalf("fresh file: %+v", p)
	}
	if info, _ := os.Stat(path); info.Size() != size || info.Mode().Perm() != 0o600 {
		t.Fatalf("file: %d bytes, %v", info.Size(), info.Mode())
	}
	// One writer to a file.
	if _, err := Create(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("second writer: %v", err)
	}

	before := Read(path).Seq
	w.Publish(true, [2]float32{0.25, 0.75}, [2]float32{0.4, 0.6})
	p := Read(path)
	if !p.Valid || p.U != [2]float32{0.25, 0.75} || p.V != [2]float32{0.4, 0.6} {
		t.Fatalf("packet: %+v", p)
	}
	// Each packet moves the sequence, and leaves it even.
	if p.Seq == before || p.Seq%2 != 0 {
		t.Fatalf("sequence %d after %d", p.Seq, before)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if p := Read(path); !p.Found || p.Valid {
		t.Fatalf("closed file: %+v", p)
	}
	// The lock went with the writer.
	w, err = Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
}
