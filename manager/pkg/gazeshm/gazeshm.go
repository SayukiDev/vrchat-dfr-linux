// Package gazeshm reads the shared gaze file the OpenXR bridge publishes
// (shared/gaze_shm.h), to show whether gaze is arriving. It only looks: the
// file is DXVK's to consume.
package gazeshm

import (
	"encoding/binary"
	"math"
	"os"
)

// DefaultPath is where the bridge writes unless told otherwise.
const DefaultPath = "/dev/shm/vrchat_dfr_gaze"

const (
	magic   = 0x325a4147 // "GAZ2"
	version = 1
	size    = 64
)

// Packet is one reading of the file.
type Packet struct {
	// Found says the file is there and is the bridge's.
	Found bool
	Seq   uint32
	Valid bool
	// U and V are the gaze of the left and right eye, 0 to 1 from the top
	// left of each eye's image.
	U, V [2]float32
}

// Read reads the file at path. A file that is missing, short or of another
// format is not found; a packet caught mid-write (odd sequence) is found and
// not valid.
func Read(path string) Packet {
	data, err := os.ReadFile(path)
	if err != nil || len(data) < size {
		return Packet{}
	}
	word := func(i int) uint32 { return binary.LittleEndian.Uint32(data[i*4:]) }
	if word(0) != magic || word(1) != version || word(2) != size {
		return Packet{}
	}
	p := Packet{Found: true, Seq: word(3)}
	if p.Seq%2 != 0 || word(4) != 1 {
		return p
	}
	p.Valid = true
	for e := 0; e < 2; e++ {
		p.U[e] = math.Float32frombits(word(5 + e))
		p.V[e] = math.Float32frombits(word(7 + e))
	}
	return p
}
