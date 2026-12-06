package httpapi

import (
	"strconv"
	"testing"
	"time"
)

func TestModelDiscoveryCacheExpiresAndBoundsKeys(t *testing.T) {
	var c modelDiscoveryCache
	now := time.Unix(1700000000, 0)
	c.store("expired", assistantDiscoveryEntry{expires: now.Add(time.Second)}, now)
	c.store("cursor", assistantDiscoveryEntry{expires: now.Add(time.Second), staleUntil: now.Add(time.Hour)}, now)
	if _, ok := c.load("expired", now.Add(time.Second)); ok {
		t.Fatal("expired HTTP entry is still cached")
	}
	if _, ok := c.load("cursor", now.Add(time.Minute)); !ok {
		t.Fatal("lost Cursor fallback during grace period")
	}
	if _, ok := c.load("cursor", now.Add(time.Hour)); ok {
		t.Fatal("expired Cursor fallback is still cached")
	}
	c.store("sweep", assistantDiscoveryEntry{expires: now.Add(time.Second)}, now)
	for i := 0; i < 1000; i++ {
		at := now.Add(time.Minute)
		c.store(strconv.Itoa(i), assistantDiscoveryEntry{expires: at.Add(time.Duration(i+1) * time.Second)}, at)
	}
	if n := len(c.entries); n != assistantDiscoveryCacheLimit {
		t.Fatalf("retained %d entries; want %d", n, assistantDiscoveryCacheLimit)
	}
	if _, ok := c.entries["sweep"]; ok {
		t.Fatal("expired entry survived write sweep")
	}
	if _, ok := c.entries["0"]; ok {
		t.Fatal("oldest entry survived cache pressure")
	}
	if _, ok := c.entries["999"]; !ok {
		t.Fatal("latest entry missing")
	}
}
