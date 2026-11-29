package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/capitnflam/flamconf/internal/config"
)

// A command that changes the install state waits for another one holding
// the lock, such as an install still asking its questions.
func TestInstallWaitsForTheLock(t *testing.T) {
	isolateHome(t)
	unlock, err := config.Lock(func() {})
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := run(t, "--registry", exampleRegistry, "install", "nvim")
		done <- result{out, err}
	}()
	select {
	case r := <-done:
		t.Fatalf("install should wait for the lock: %v\n%s", r.err, r.out)
	case <-time.After(200 * time.Millisecond):
	}
	unlock()
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("%v\n%s", r.err, r.out)
		}
		if !strings.Contains(r.out, "Waiting for another flamconf command to finish...") || !strings.Contains(r.out, "created") {
			t.Errorf("output:\n%s", r.out)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("install should go on once the lock is released")
	}
}
