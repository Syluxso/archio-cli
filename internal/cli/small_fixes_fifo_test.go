//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A read of a FIFO waits for a writer. When a command blocks there, the
// test opens the FIFO for writing once, so the read ends and the test fails
// with a message instead of a hang.
func TestHealthAndAuditDoNotBlockOnAFIFO(t *testing.T) {
	for _, command := range []string{"health", "audit"} {
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{
			".archio/project.yaml": "version: 1\nexamples: .archio/examples\nfiles:\n  arch: archio.arch.md\nexceptions:\n  []\n",
		})
		fifo := filepath.Join(dir, "archio.arch.md")
		if err := syscall.Mkfifo(fifo, 0o644); err != nil {
			t.Skipf("mkfifo: %v", err)
		}
		type result struct {
			out string
			err error
		}
		done := make(chan result, 1)
		go func() {
			out, _, err := run(t, dir, command)
			done <- result{out, err}
		}()
		var got result
		select {
		case got = <-done:
		case <-time.After(10 * time.Second):
			if w, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				_ = w.Close()
				select {
				case <-done:
				case <-time.After(10 * time.Second):
				}
			}
			t.Fatalf("%s blocked on a FIFO at the arch path", command)
		}
		switch command {
		case "health":
			smallFixSilent(t, got.err, got.out)
			if got.out != "not a regular file arch: archio.arch.md\n" {
				t.Fatalf("health stdout:\n%s", got.out)
			}
		case "audit":
			if got.err == nil || !strings.Contains(got.err.Error(), "not a regular file: ") {
				t.Fatalf("audit: err=%v\n%s", got.err, got.out)
			}
		}
	}
}
