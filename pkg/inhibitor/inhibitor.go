// Package inhibitor keeps the machine awake while the media server is feeding a cast.
package inhibitor

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"frog-cast/pkg/execresolver"
	_logger "frog-cast/pkg/logger"
)

// leaseDuration outlasts what a receiver buffers between two requests, and a short pause.
const leaseDuration = 10 * time.Minute

var shared = &Inhibitor{lease: leaseDuration}

// Refresh keeps sleep off for leaseDuration from now.
func Refresh() {
	if err := shared.Refresh(); err != nil {
		_logger.Logger.Error("Sleep stays allowed while casting", "error", err)
	}
}

// Inhibitor holds sleep off through one helper process, which lives until the
// lease runs out.
type Inhibitor struct {
	lease time.Duration

	mu     sync.Mutex
	helper *helper
	expiry *time.Timer
}

// helper is a running inhibit command around cat. Closing release ends cat and
// with it the command; so does the end of this process, however it ends.
type helper struct {
	cmd     *exec.Cmd
	release io.Closer
	stderr  bytes.Buffer
}

// Refresh extends the lease, starting the helper if none is running.
func (i *Inhibitor) Refresh() error {
	i.mu.Lock()
	defer i.mu.Unlock()

	if i.helper != nil {
		i.expiry.Reset(i.lease)
		return nil
	}
	h, err := startHelper()
	if err != nil {
		return err
	}
	i.helper = h
	i.expiry = time.AfterFunc(i.lease, func() { h.release.Close() })
	go i.reap(h)
	return nil
}

// reap waits for h to end, for whatever reason, so the next Refresh starts another.
func (i *Inhibitor) reap(h *helper) {
	err := h.cmd.Wait()
	i.mu.Lock()
	i.expiry.Stop()
	i.helper = nil
	i.mu.Unlock()
	if err != nil {
		_logger.Logger.Error("Sleep inhibitor ended", "error", err, "stderr", h.stderr.String())
	}
}

func startHelper() (*helper, error) {
	command, err := inhibitCommand()
	if err != nil {
		return nil, err
	}
	h := &helper{cmd: exec.Command(command[0], command[1:]...)}
	h.cmd.Stderr = &h.stderr
	if h.release, err = h.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if err := h.cmd.Start(); err != nil {
		return nil, fmt.Errorf("start sleep inhibitor: %w", err)
	}
	return h, nil
}

// inhibitCommand holds sleep off for as long as the cat it runs lives.
func inhibitCommand() ([]string, error) {
	switch runtime.GOOS {
	case "darwin":
		return []string{execresolver.Find("caffeinate"), "-i", "cat"}, nil
	case "linux":
		return []string{execresolver.Find("systemd-inhibit"), "--what=idle:sleep", "--who=frog-cast",
			"--why=Streaming media", "--mode=block", "cat"}, nil
	}
	return nil, fmt.Errorf("sleep inhibition is not supported on %s", runtime.GOOS)
}
