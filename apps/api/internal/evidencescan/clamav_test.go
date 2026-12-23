package evidencescan

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func startClamAVTestServer(t *testing.T, response string) string {
	t.Helper()
	socketPath := filepath.Join(t.TempDir(), "clamav.sock")
	listener, err := net.Listen("unix", socketPath)
	if err != nil { t.Fatal(err) }
	t.Cleanup(func(){ _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil { return }
		defer conn.Close()
		reader := make([]byte, 10)
		if _, err := io.ReadFull(conn, reader); err != nil || string(reader) != "zINSTREAM\x00" { return }
		for {
			var size [4]byte
			if _, err := io.ReadFull(conn, size[:]); err != nil { return }
			n := binary.BigEndian.Uint32(size[:])
			if n == 0 { break }
			if _, err := io.CopyN(io.Discard, conn, int64(n)); err != nil { return }
		}
		_, _ = io.WriteString(conn, response+"\x00")
	}()
	return "unix://" + socketPath
}

func TestClamAVScannerCleanAndRejected(t *testing.T) {
	for _, tc := range []struct{ response string; want Verdict }{
		{"stream: OK", VerdictClean},
		{"stream: Eicar-Test-Signature FOUND", VerdictRejected},
	} {
		address := startClamAVTestServer(t, tc.response)
		scanner := &ClamAVScanner{network:"unix", address:strings.TrimPrefix(address, "unix://"), maxBytes:1024, timeout:time.Second}
		got, err := scanner.Scan(context.Background(), strings.NewReader("same evidence bytes"))
		if err != nil || got != tc.want { t.Fatalf("Scan()=(%q,%v), want (%q,nil)",got,err,tc.want) }
	}
}

func TestClamAVScannerFailsClosedOnInvalidOrIncompleteResponse(t *testing.T) {
	for _, response := range []string{"stream: ERROR", "stream: : OK", "stream: FOUND", "stream: unexpected: OK", "unexpected", ""} {
		address := startClamAVTestServer(t, response)
		scanner := &ClamAVScanner{network:"unix", address:strings.TrimPrefix(address, "unix://"), maxBytes:1024, timeout:time.Second}
		got, err := scanner.Scan(context.Background(), strings.NewReader("content"))
		if err == nil || got == VerdictClean { t.Fatalf("response %q returned (%q,%v), want error/no clean",response,got,err) }
	}
}

func TestClamAVScannerEnforcesByteLimit(t *testing.T) {
	address := startClamAVTestServer(t, "stream: OK")
	scanner := &ClamAVScanner{network:"unix", address:strings.TrimPrefix(address, "unix://"), maxBytes:3, timeout:time.Second}
	got, err := scanner.Scan(context.Background(), strings.NewReader("four"))
	if err == nil || got == VerdictClean { t.Fatalf("oversize Scan()=(%q,%v), want error/no clean",got,err) }
}

func TestNewClamAVScannerValidatesEndpoint(t *testing.T) {
	cases := []string{"", "http://scanner:3310", "tcp://0.0.0.0:3310", "tcp://127.0.0.1:3310", "tcp://8.8.8.8:3310", "unix://relative.sock"}
	for _, address := range cases {
		if _, err := NewClamAVScanner(address, 1024, time.Second); err == nil {
			t.Errorf("NewClamAVScanner(%q) unexpectedly succeeded",address)
		}
	}
	if _, err := NewClamAVScanner("unix:///run/clamav/clamd.ctl", 1024, time.Second); err != nil {
		t.Fatalf("valid unix socket rejected: %v",err)
	}
	if _, err := NewClamAVScanner("tcp://clamav.internal:3310", 1024, time.Second); err != nil {
		t.Fatalf("valid private service endpoint rejected: %v",err)
	}
}


func TestClamAVScannerFailsClosedWhenUnavailableOrTimedOut(t *testing.T) {
	t.Run("unavailable", func(t *testing.T) {
		socketPath := filepath.Join(t.TempDir(), "missing-clamd.sock")
		scanner := &ClamAVScanner{
			network: "unix", address: socketPath, maxBytes: 1024, timeout: 50 * time.Millisecond,
		}
		got, err := scanner.Scan(context.Background(), strings.NewReader("evidence bytes"))
		if !errors.Is(err, ErrScannerUnavailable) || got == VerdictClean {
			t.Fatalf("unavailable scanner returned (%q, %v), want unavailable error and no clean verdict", got, err)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		socketPath := filepath.Join(t.TempDir(), "slow-clamd.sock")
		listener, err := net.Listen("unix", socketPath)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = listener.Close() })

		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
			header := make([]byte, len("zINSTREAM\\x00"))
			if _, err := io.ReadFull(conn, header); err != nil {
				return
			}
			for {
				var size [4]byte
				if _, err := io.ReadFull(conn, size[:]); err != nil {
					return
				}
				n := binary.BigEndian.Uint32(size[:])
				if n == 0 {
					break
				}
				if _, err := io.CopyN(io.Discard, conn, int64(n)); err != nil {
					return
				}
			}
			time.Sleep(200 * time.Millisecond)
			_, _ = io.WriteString(conn, "stream: OK\\x00")
		}()

		scanner := &ClamAVScanner{
			network: "unix", address: socketPath, maxBytes: 1024, timeout: 50 * time.Millisecond,
		}
		got, err := scanner.Scan(context.Background(), strings.NewReader("evidence bytes"))
		if err == nil || got == VerdictClean {
			t.Fatalf("timed-out scanner returned (%q, %v), want error and no clean verdict", got, err)
		}
	})
}
