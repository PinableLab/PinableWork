// Package keylock provides locks whose storage follows active keys rather than
// the history of every key that was ever used.
package keylock

import "sync"

// Table's zero value is ready to use. It must not be copied after first use.
type Table struct {
	mu      sync.Mutex
	entries map[string]*entry
}

type entry struct {
	lock sync.RWMutex
	refs int // both holders and waiters
}

// For returns a reusable handle. Getting a handle by itself does not allocate
// or retain an entry. Equal keys from one table always synchronize.
func (t *Table) For(key string) Lock { return Lock{t, key} }

// Lock is a comparable handle for one key in its table. Its zero value
// is not usable; use Table.For.
type Lock struct {
	table *Table
	key   string
}

func (l Lock) retain() *entry {
	t := l.table
	t.mu.Lock()
	defer t.mu.Unlock()
	e := t.entries[l.key]
	if e == nil {
		e = &entry{}
		if t.entries == nil {
			t.entries = make(map[string]*entry)
		}
		t.entries[l.key] = e
	}
	e.refs++
	return e
}

func (l Lock) current() *entry {
	t := l.table
	t.mu.Lock()
	defer t.mu.Unlock()
	e := t.entries[l.key]
	if e == nil {
		panic("keylock: unlock of an unlocked key")
	}
	return e
}

func (l Lock) release(e *entry) {
	t := l.table
	t.mu.Lock()
	defer t.mu.Unlock()
	e.refs--
	if e.refs == 0 {
		delete(t.entries, l.key)
	}
}

func (l Lock) Lock()  { l.retain().lock.Lock() }
func (l Lock) RLock() { l.retain().lock.RLock() }

func (l Lock) TryLock() bool {
	e := l.retain()
	if e.lock.TryLock() {
		return true
	}
	l.release(e)
	return false
}

func (l Lock) TryRLock() bool {
	e := l.retain()
	if e.lock.TryRLock() {
		return true
	}
	l.release(e)
	return false
}

func (l Lock) Unlock() {
	e := l.current()
	e.lock.Unlock()
	l.release(e)
}

func (l Lock) RUnlock() {
	e := l.current()
	e.lock.RUnlock()
	l.release(e)
}
