package gazeshm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// ErrLocked says another program is the file's writer: the OpenXR bridge,
// or another manager.
var ErrLocked = errors.New("別のプログラムが視線ファイルに書き込んでいます (視線ブリッジを停止してください)")

// Writer publishes gaze to the shared file, as the OpenXR bridge does
// (shared/gaze_shm.h). There is one writer to a file: it holds an exclusive
// lock on it for as long as it is open.
type Writer struct {
	f   *os.File
	mem []byte
}

// Create opens the file at path for writing, making it if it is not there.
// It starts with no valid gaze.
func Create(path string) (*Writer, error) {
	// The flags are the bridge's: never through a link, and never waiting
	// on something that is not a file.
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Writer, error) {
		f.Close()
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		return fail(err)
	}
	if !info.Mode().IsRegular() {
		return fail(fmt.Errorf("視線ファイルが通常のファイルではありません: %s", path))
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return fail(ErrLocked)
		}
		return fail(err)
	}
	if info.Size() < size {
		if err := f.Truncate(size); err != nil {
			return fail(err)
		}
	}
	mem, err := syscall.Mmap(int(f.Fd()), 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return fail(err)
	}
	w := &Writer{f: f, mem: mem}
	w.Publish(false, [2]float32{0.5, 0.5}, [2]float32{0.5, 0.5})
	return w, nil
}

// store writes one word as the reader loads it: whole.
func (w *Writer) store(i int, v uint32) {
	// A mapping starts at a page, so every word of it is aligned.
	atomic.StoreUint32((*uint32)(unsafe.Pointer(&w.mem[i*4])), v)
}

// Publish writes one packet. An invalid one still counts as a heartbeat:
// the reader sees the writer alive, with no gaze to give.
func (w *Writer) Publish(valid bool, u, v [2]float32) {
	// The sequence is odd while the packet is being written, and the
	// reader takes only a packet whose even sequence did not move.
	seq := (atomic.LoadUint32((*uint32)(unsafe.Pointer(&w.mem[3*4]))) + 1) | 1
	w.store(3, seq)
	w.store(0, magic)
	w.store(1, version)
	w.store(2, size)
	flag := uint32(0)
	if valid {
		flag = 1
	}
	w.store(4, flag)
	for e := 0; e < 2; e++ {
		w.store(5+e, math.Float32bits(u[e]))
		w.store(7+e, math.Float32bits(v[e]))
	}
	// Word 9 is the settings revision, which is not the gaze writer's.
	for i := configWord + 1; i < 16; i++ {
		w.store(i, 0)
	}
	w.store(3, seq+1)
}

// Close marks the gaze invalid, so that the reader stops using it at once,
// and lets the file go.
func (w *Writer) Close() error {
	w.Publish(false, [2]float32{0.5, 0.5}, [2]float32{0.5, 0.5})
	err := syscall.Munmap(w.mem)
	w.mem = nil
	if cerr := w.f.Close(); err == nil {
		err = cerr
	}
	return err
}

// configWord is the settings revision: the reader reloads the live settings
// file when this word differs from the one it last saw. It belongs to
// whoever changes the settings, whichever program writes the gaze.
const configWord = 9

// Touch tells the reader of the gaze file at path that the live settings
// changed, by storing a new settings revision in it. It takes no lock and
// leaves the gaze alone, so it works beside a running writer. Where no
// writer has made the file yet, Touch makes it, empty of gaze: a reader
// that maps it later still sees the revision.
func Touch(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("視線ファイルが通常のファイルではありません: %s", path)
	}
	if info.Size() < size {
		if err := f.Truncate(size); err != nil {
			return err
		}
	}
	mem, err := syscall.Mmap(int(f.Fd()), 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return err
	}
	defer syscall.Munmap(mem)
	word := (*uint32)(unsafe.Pointer(&mem[configWord*4]))
	// A time, not a count: a file made anew after a reboot must not come
	// back to a revision a running reader has already seen.
	next := uint32(time.Now().UnixMilli())
	if next == atomic.LoadUint32(word) {
		next++
	}
	atomic.StoreUint32(word, next)
	return nil
}

// Revision is the settings revision in the gaze file at path, 0 where there
// is no file.
func Revision(path string) uint32 {
	data, err := os.ReadFile(path)
	if err != nil || len(data) < size {
		return 0
	}
	return binary.LittleEndian.Uint32(data[configWord*4:])
}
