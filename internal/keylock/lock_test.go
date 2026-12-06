package keylock

import (
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestCompletedKeysRetire(t *testing.T) {
	var table Table
	for i := 0; i < 4000; i++ {
		l := table.For(strconv.Itoa(i))
		l.Lock()
		l.Unlock()
	}
	if len(table.entries) != 0 {
		t.Fatalf("retained %d keys", len(table.entries))
	}
}

func TestWaiterKeepsEntryAndOtherKeyDoesNotWait(t *testing.T) {
	var table Table
	l := table.For("same")
	l.Lock()
	entered := make(chan struct{})
	unlock := make(chan struct{})
	done := make(chan struct{})
	go func() { defer close(done); l.Lock(); defer l.Unlock(); close(entered); <-unlock }()
	deadline := time.Now().Add(time.Second)
	for {
		table.mu.Lock()
		refs := table.entries["same"].refs
		table.mu.Unlock()
		if refs == 2 {
			break
		}
		if time.Now().After(deadline) {
			l.Unlock()
			close(unlock)
			t.Fatal("waiter did not retain key")
		}
		time.Sleep(time.Millisecond)
	}
	other := table.For("other")
	if !other.TryLock() {
		l.Unlock()
		close(unlock)
		t.Fatal("other key blocked")
	}
	other.Unlock()
	if l.TryLock() {
		l.Unlock()
		l.Unlock()
		close(unlock)
		t.Fatal("exclusive lock admitted a second writer")
	}
	l.Unlock()
	<-entered
	if l.TryRLock() {
		l.RUnlock()
		close(unlock)
		t.Fatal("reader admitted beside writer")
	}
	close(unlock)
	<-done
	if len(table.entries) != 0 {
		t.Fatalf("retained %d keys", len(table.entries))
	}
}

func TestSharedSameKeyHandleSerializes(t *testing.T) {
	var table Table
	l := table.For("same")
	var wg sync.WaitGroup
	n := 0
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			for j := 0; j < 1000; j++ {
				l.Lock()
				n++
				l.Unlock()
			}
		})
	}
	wg.Wait()
	if n != 8000 || len(table.entries) != 0 {
		t.Fatalf("counter=%d, retained=%d", n, len(table.entries))
	}
	l.RLock()
	if !l.TryRLock() {
		l.RUnlock()
		t.Fatal("reader blocked by reader")
	}
	l.RUnlock()
	l.RUnlock()
}
