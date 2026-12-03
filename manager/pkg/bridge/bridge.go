// Package bridge runs openxr-gaze-bridge, the process that reads gaze from
// the OpenXR runtime and publishes it for DXVK.
package bridge

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// keep is how many lines of the bridge's output are kept to show.
const keep = 200

// Runner starts and stops the bridge and keeps the end of its output.
type Runner struct {
	// Changed, if set, is called as the bridge starts, stops or writes a
	// line, from any goroutine.
	Changed func()

	mu    sync.Mutex
	cmd   *exec.Cmd
	done  chan struct{}
	lines []string
	err   string
}

// Running reports whether the bridge this runner started is alive.
func (r *Runner) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cmd != nil
}

// Err is why the bridge last ended, "" if it did not fail.
func (r *Runner) Err() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}

// Output is the end of what the bridge wrote.
func (r *Runner) Output() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.lines, "\n")
}

func (r *Runner) changed() {
	if r.Changed != nil {
		r.Changed()
	}
}

func (r *Runner) add(line string) {
	r.mu.Lock()
	r.lines = append(r.lines, line)
	if len(r.lines) > keep {
		r.lines = append(r.lines[:0], r.lines[len(r.lines)-keep:]...)
	}
	r.mu.Unlock()
	r.changed()
}

// Start runs the bridge at path with args. One already running is left be.
func (r *Runner) Start(path string, args []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cmd != nil {
		return nil
	}
	if path == "" {
		return errors.New("ブリッジの実行ファイルが設定されていません")
	}
	if _, err := os.Stat(path); err != nil {
		return err
	}
	cmd := exec.Command(path, args...)
	// Its own process group, so a signal to the manager's terminal leaves
	// the stopping to Stop, which lets the bridge invalidate its output.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, in := io.Pipe()
	cmd.Stdout, cmd.Stderr = in, in
	if err := cmd.Start(); err != nil {
		in.Close()
		return err
	}
	r.cmd, r.err = cmd, ""
	r.lines = append(r.lines, "--- "+time.Now().Format("15:04:05")+" 起動: "+path+" "+strings.Join(args, " "))
	done := make(chan struct{})
	r.done = done
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			r.add(sc.Text())
		}
	}()
	go func() {
		err := cmd.Wait()
		in.Close()
		r.mu.Lock()
		stopped := r.cmd != cmd
		if r.cmd == cmd {
			r.cmd = nil
		}
		// One ended by Stop is not a failure.
		if err != nil && !stopped {
			r.err = err.Error()
		}
		r.mu.Unlock()
		close(done)
		r.add("--- " + time.Now().Format("15:04:05") + " 終了")
	}()
	go r.changed()
	return nil
}

// Stop ends the bridge, with SIGTERM so that it marks its gaze invalid, and
// waits for it a moment.
func (r *Runner) Stop() {
	r.mu.Lock()
	cmd, done := r.cmd, r.done
	r.cmd = nil
	r.mu.Unlock()
	if cmd == nil {
		return
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
	}
	r.changed()
}
