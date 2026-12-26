package xray

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	header4 = "  sl  local_address rem_address   st tx_queue rx_queue\n"
	header6 = "  sl  local_address remote_address   st tx_queue rx_queue\n"
	row4    = "   0: 0100007F:FFFF 0100007F:FFFE 01 00000000:00000000\n"
	row6    = "   0: 00000000000000000000000001000000:FFFD 00000000000000000000000001000000:FFFE 01 00000000:00000000\n"
)

func TestCountTCPLocalEstablishedOnly(t *testing.T) {
	fs := fstest.MapFS{
		"tcp": {Data: []byte(header4 + row4 +
			"   1: 0100007F:FFFE 0100007F:FFFF 01\n" + // Selected remote port only.
			"   2: 00000000:FFFF 00000000:0000 0A\n" + // Listener.
			"   3: 0100007F:FFFF 0100007F:FFFE 06\n" + // TIME_WAIT.
			"   4: 0100007F:FFFF 0100007F:FFFC 01\n")},
		"tcp6": {Data: []byte(header6 + row6)},
		"udp":  {Data: []byte(header4 + row4)},
	}
	ports := map[uint16]bool{0xffff: true, 0xfffd: true}
	if n, err := countTCP(t.Context(), fs, ports); err != nil || n != 3 {
		t.Errorf("got %d, %v, want three matching sockets", n, err)
	}
	fs["tcp"].Data = []byte(header4)
	fs["tcp6"].Data = []byte(header6)
	if n, err := countTCP(t.Context(), fs, ports); err != nil || n != 0 {
		t.Errorf("got %d, %v, want zero for valid empty tables", n, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := countTCP(ctx, fs, ports); !errors.Is(err, context.Canceled) {
		t.Error("cancellation ignored")
	}
}

func TestTCPRejectsIncompleteData(t *testing.T) {
	fs := fstest.MapFS{"tcp": {Data: []byte(header4 + row4)}}
	ports := map[uint16]bool{0xffff: true}
	check := func() {
		t.Helper()
		if n, err := countTCP(t.Context(), fs, ports); n != 0 || err != errTCP {
			t.Error("partial socket count returned")
		}
	}
	check() // Missing IPv6 table.
	for _, invalid := range []string{
		"", row6, "unexpected header\n", header6 + row4,
		header6 + "truncated\n", header6 + strings.Replace(row6, "FFFD", "XXXX", 1),
		header6 + strings.Replace(row6, " 01 ", " ?? ", 1),
		header6 + strings.Repeat("x", 1<<17),
	} {
		fs["tcp6"] = &fstest.MapFile{Data: []byte(invalid)}
		check()
	}
}

func TestTCPRequiresExplicitUniquePorts(t *testing.T) {
	if read, err := NewTCP(nil); err != nil || read != nil {
		t.Error("missing port list must disable the source")
	}
	for _, ports := range [][]uint16{{0}, {0xffff, 0xffff}} {
		if read, err := NewTCP(ports); read != nil || err == nil {
			t.Error("invalid port list accepted")
		}
	}
	if read, err := NewTCP([]uint16{0xffff}); read == nil || err != nil {
		t.Error("valid port list rejected")
	}
}
