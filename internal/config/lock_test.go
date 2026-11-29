package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLockWaitsForTheHolder(t *testing.T) {
	t.Setenv(EnvConfigDir, filepath.Join(t.TempDir(), "config"))
	unlock, err := Lock(func() { t.Error("the first lock should not wait") })
	if err != nil {
		t.Fatal(err)
	}
	waited := make(chan struct{})
	got := make(chan func())
	go func() {
		u, err := Lock(func() { close(waited) })
		if err != nil {
			t.Error(err)
		}
		got <- u
	}()
	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		t.Fatal("the second lock should say it is waiting")
	}
	select {
	case <-got:
		t.Fatal("the second lock should wait for the first to be released")
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	select {
	case u := <-got:
		u()
	case <-time.After(5 * time.Second):
		t.Fatal("the second lock should be taken once the first is released")
	}
}

// The OS lock keeps out another open file, as another process would hold.
func TestLockFileExcludesAnotherFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), LockFileName)
	open := func() *os.File {
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	a, b := open(), open()
	if ok, err := tryLockFile(a); !ok || err != nil {
		t.Fatalf("first lock: %v, %v", ok, err)
	}
	if ok, err := tryLockFile(b); ok || err != nil {
		t.Fatalf("second lock while held: %v, %v", ok, err)
	}
	if err := unlockFile(a); err != nil {
		t.Fatal(err)
	}
	if ok, err := tryLockFile(b); !ok || err != nil {
		t.Fatalf("second lock once released: %v, %v", ok, err)
	}
	if err := unlockFile(b); err != nil {
		t.Fatal(err)
	}
}
