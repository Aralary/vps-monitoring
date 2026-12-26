package network

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
	"time"
)

func file(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text + "\n")} }

type hookedFS struct {
	fstest.MapFS
	before func(string)
}

func (f hookedFS) ReadFile(name string) ([]byte, error) {
	f.before(name)
	return f.MapFS.ReadFile(name)
}

func TestIdentityAndCounterTiming(t *testing.T) {
	const dir = "sys/class/net/demo0/"
	const rx, tx, index = dir + "statistics/rx_bytes", dir + "statistics/tx_bytes", dir + "ifindex"
	files := fstest.MapFS{
		rx: file("100"), tx: file("500"), index: file("4"), dir + "operstate": file("up"),
	}
	start := time.Unix(100, 0)
	now := start
	s := New("demo0")
	s.now = func() time.Time { return now }
	read := func() (in, out *float64) {
		t.Helper()
		n, err := s.Read(t.Context())
		if err != nil || n.State != "up" {
			t.Fatal("expected interface state")
		}
		return n.RXBytesPerSec, n.TXBytesPerSec
	}
	s.root = hookedFS{files, func(path string) {
		if path == tx {
			now = now.Add(900 * time.Millisecond)
		}
	}}
	read()
	s.root = files
	now = start.Add(time.Second)
	files[rx], files[tx] = file("1100"), file("600")
	if in, out := read(); in == nil || *in != 1000 || out == nil || *out != 1000 {
		t.Fatal("rates must use the elapsed time of each counter")
	}
	s.root = hookedFS{files, func(path string) {
		if path == rx {
			files[index] = file("5")
		}
	}}
	now = now.Add(time.Second)
	if in, out := read(); in != nil || out != nil {
		t.Fatal("used mixed readings across a device replacement")
	}
	s.root = files
	delete(files, index)
	for range 2 {
		now = now.Add(time.Second)
		if in, out := read(); in != nil || out != nil {
			t.Fatal("computed a rate without an interface index")
		}
	}
}

func TestDefaultInterface(t *testing.T) {
	const zero = "00000000000000000000000000000000"
	files := fstest.MapFS{
		ipv4Routes: file(`Iface Destination Gateway Flags RefCnt Use Metric Mask MTU Window IRTT
short
local 00000001 00000000 0001 0 0 1 00000000 0 0 0
subnet 00000000 00000000 0001 0 0 1 00FFFFFF 0 0 0
offline 00000000 00000000 0000 0 0 1 00000000 0 0 0
reject 00000000 00000000 0201 0 0 1 00000000 0 0 0
broken 00000000 00000000 0001 0 0 x 00000000 0 0 0
../skip 00000000 00000000 0001 0 0 1 00000000 0 0 0
slow 00000000 00000000 0003 0 0 100 00000000 0 0 0
fast 00000000 00000000 0001 0 0 20 00000000 0 0 0
equal 00000000 00000000 0001 0 0 20 00000000 0 0 0`),
		ipv6Routes: file(zero + " 00 " + zero + " 00 " + zero + " 0000001a 00000000 00000000 00000001 demo6"),
	}
	if got := defaultInterface(t.Context(), files); got != "fast" {
		t.Fatalf("default IPv4 interface = %q", got)
	}
	files[ipv4Routes] = file("* 00000000 00000000 0001 0 0 0 00000000 0 0 0")
	if got := defaultInterface(t.Context(), files); got != "demo6" {
		t.Fatalf("route without a device shadowed IPv6: %q", got)
	}
	delete(files, ipv4Routes)
	if got := defaultInterface(t.Context(), files); got != "demo6" {
		t.Fatalf("default IPv6 interface = %q", got)
	}
	files[ipv6Routes] = file(zero + " 00 " + zero + " 00 " + zero + " ffffffff 00000000 00000000 00200200 lo")
	if got := defaultInterface(t.Context(), files); got != "" {
		t.Fatalf("unexpected route through %q", got)
	}
}

func TestCounterRatesAndRecovery(t *testing.T) {
	const dir = "sys/class/net/demo.1/"
	const rx, tx = dir + "statistics/rx_bytes", dir + "statistics/tx_bytes"
	files := fstest.MapFS{
		ipv4Routes:        file("other 00000000 00000000 0003 0 0 1 00000000"),
		dir + "operstate": file("up"),
		dir + "ifindex":   file("3"),
		rx:                file("9007199254740992"), tx: file("50"),
	}
	now := time.Unix(100, 0)
	s := New("demo.1")
	s.root, s.now = files, func() time.Time { return now }
	check := func(state string, wantRX, wantTX float64) {
		t.Helper()
		got, err := s.Read(t.Context())
		if err != nil || got.Interface != "demo.1" || got.State != state {
			t.Fatalf("unexpected network sample: %+v, %v", got, err)
		}
		// Negative expectations stand for an unavailable rate.
		for _, pair := range []struct {
			value *float64
			want  float64
		}{{got.RXBytesPerSec, wantRX}, {got.TXBytesPerSec, wantTX}} {
			if pair.value == nil && pair.want >= 0 || pair.value != nil && *pair.value != pair.want {
				t.Fatalf("unexpected rate, want %g (negative means unavailable)", pair.want)
			}
		}
	}
	check("up", -1, -1)
	now = now.Add(500 * time.Millisecond)
	files[rx] = file("9007199254740993") // Subtract before float conversion.
	check("up", 2, 0)
	now = now.Add(2 * time.Second)
	files[rx], files[tx] = file("10"), file("140")
	check("up", -1, 45)
	now = now.Add(time.Second)
	files[rx], files[tx] = file("19"), file("broken")
	delete(files, dir+"operstate")
	check("", 9, -1)
	now = now.Add(time.Second)
	files[dir+"operstate"], files[tx] = file("down"), file("1000")
	check("down", 0, -1)
	check("down", -1, -1) // No elapsed time.
	now = now.Add(time.Second)
	files[dir+"ifindex"] = file("4")
	check("down", -1, -1)
}

func TestChangesAndGapsRequireFreshCounters(t *testing.T) {
	files := fstest.MapFS{}
	for _, name := range []string{"demoA", "demoB"} {
		files["sys/class/net/"+name+"/ifindex"] = file("3")
		files["sys/class/net/"+name+"/statistics/rx_bytes"] = file("50")
	}
	now := time.Unix(100, 0)
	s := New("")
	s.root, s.now = files, func() time.Time { return now }
	first := func(name string) {
		t.Helper()
		now = now.Add(time.Second)
		files[ipv4Routes] = file(name + " 00000000 00000000 0003 0 0 10 00000000")
		got, err := s.Read(t.Context())
		if err != nil || got.Interface != name || got.RXBytesPerSec != nil {
			t.Fatalf("expected a fresh baseline for %s: %+v, %v", name, got, err)
		}
	}
	first("demoA")
	first("demoB")
	delete(files, ipv4Routes)
	if got, err := s.Read(t.Context()); err == nil || got != nil {
		t.Fatal("expected unavailable network without a default route")
	}
	first("demoB")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := s.Read(ctx); !errors.Is(err, context.Canceled) || got != nil {
		t.Fatal("expected cancellation")
	}
	first("demoB")
}
