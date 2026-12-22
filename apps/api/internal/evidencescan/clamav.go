package evidencescan

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	clamAVDefaultTimeout = 2 * time.Minute
	clamAVChunkSize      = 32 * 1024
	clamAVResponseLimit  = 4096
)

// ClamAVScanner speaks clamd's INSTREAM protocol. The address must be a
// unix:///absolute/socket/path or tcp://internal-host:port endpoint. TCP
// endpoints must be private-network-only and must never be exposed publicly.
type ClamAVScanner struct {
	network  string
	address  string
	maxBytes int64
	timeout  time.Duration
}

func NewClamAVScanner(address string, maxBytes int64, timeout time.Duration) (*ClamAVScanner, error) {
	if maxBytes <= 0 {
		return nil, errors.New("ClamAV scanner requires a positive byte limit")
	}
	if timeout <= 0 {
		timeout = clamAVDefaultTimeout
	}
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return nil, fmt.Errorf("parse ClamAV address: %w", err)
	}
	switch parsed.Scheme {
	case "unix":
		if parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
			return nil, errors.New("ClamAV unix address must be unix:///absolute/socket/path")
		}
		return &ClamAVScanner{network: "unix", address: parsed.Path, maxBytes: maxBytes, timeout: timeout}, nil
	case "tcp":
		if parsed.Host == "" || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return nil, errors.New("ClamAV TCP address must be tcp://internal-host:port")
		}
		host, port, err := net.SplitHostPort(parsed.Host)
		if err != nil || strings.TrimSpace(host) == "" {
			return nil, errors.New("ClamAV TCP address must include a host and port")
		}
		portNumber, err := strconv.Atoi(port)
		if err != nil || portNumber < 1 || portNumber > 65535 {
			return nil, errors.New("ClamAV TCP address has an invalid port")
		}
		if ip := net.ParseIP(host); ip != nil && (!ip.IsPrivate() || ip.IsUnspecified() || ip.IsLoopback() || ip.IsMulticast() || ip.IsLinkLocalUnicast()) {
			return nil, errors.New("ClamAV TCP address must use a private service endpoint, not a wildcard or loopback address")
		}
		return &ClamAVScanner{network: "tcp", address: parsed.Host, maxBytes: maxBytes, timeout: timeout}, nil
	default:
		return nil, errors.New("ClamAV address scheme must be unix or tcp")
	}
}

// Scan returns clean only for the exact clamd "OK" response after the entire
// stream has been sent. FOUND is a rejection; every other response fails closed.
func (s *ClamAVScanner) Scan(ctx context.Context, content io.Reader) (Verdict, error) {
	if s == nil || ctx == nil || content == nil {
		return "", ErrInvalidInput
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	dialer := net.Dialer{Timeout: s.timeout}
	conn, err := s.dial(ctx, dialer)
	if err != nil {
		return "", fmt.Errorf("%w: connect to ClamAV: %v", ErrScannerUnavailable, err)
	}
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	defer conn.Close()

	deadline := time.Now().Add(s.timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return "", fmt.Errorf("set ClamAV deadline: %w", err)
	}
	if _, err := io.WriteString(conn, "zINSTREAM\x00"); err != nil {
		return "", fmt.Errorf("start ClamAV stream: %w", err)
	}

	buffer := make([]byte, clamAVChunkSize)
	var total int64
	for {
		n, readErr := content.Read(buffer)
		if n > 0 {
			total += int64(n)
			if total > s.maxBytes {
				return "", fmt.Errorf("evidence exceeds ClamAV scan limit of %d bytes", s.maxBytes)
			}
			var size [4]byte
			binary.BigEndian.PutUint32(size[:], uint32(n))
			if err := writeAll(conn, size[:]); err != nil {
				return "", fmt.Errorf("write ClamAV chunk header: %w", err)
			}
			if err := writeAll(conn, buffer[:n]); err != nil {
				return "", fmt.Errorf("write ClamAV content: %w", err)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", fmt.Errorf("read evidence for ClamAV: %w", readErr)
		}
		if n == 0 {
			return "", errors.New("evidence reader made no progress")
		}
	}
	if total == 0 {
		return "", errors.New("ClamAV cannot scan empty evidence")
	}
	if err := writeAll(conn, []byte{0, 0, 0, 0}); err != nil {
		return "", fmt.Errorf("finish ClamAV stream: %w", err)
	}

	reader := bufio.NewReaderSize(conn, clamAVResponseLimit)
	responseBytes, err := reader.ReadSlice('\x00')
	if err != nil {
		return "", fmt.Errorf("read complete ClamAV verdict: %w", err)
	}
	if len(responseBytes) > clamAVResponseLimit {
		return "", errors.New("ClamAV response exceeds limit")
	}
	response := strings.TrimSpace(strings.TrimSuffix(string(responseBytes), "\x00"))
	if !strings.HasPrefix(response, "stream: ") {
		return "", fmt.Errorf("invalid ClamAV response: %q", response)
	}
	verdict := strings.TrimPrefix(response, "stream: ")
	switch {
	case verdict == "OK":
		return VerdictClean, nil
	case strings.HasSuffix(verdict, " FOUND") && strings.TrimSuffix(verdict, " FOUND") != "":
		return VerdictRejected, nil
	default:
		return "", fmt.Errorf("ClamAV did not return a terminal verdict: %q", response)
	}
}

// dial resolves TCP names once and pins the connection to a private address.
// This prevents a typo or public DNS record from sending financial evidence to
// an unauthenticated public clamd socket.
func (s *ClamAVScanner) dial(ctx context.Context, dialer net.Dialer) (net.Conn, error) {
	if s.network == "unix" {
		return dialer.DialContext(ctx, "unix", s.address)
	}
	host, port, err := net.SplitHostPort(s.address)
	if err != nil { return nil, err }
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil { return nil, fmt.Errorf("resolve ClamAV private endpoint: %w", err) }
	if len(addresses) == 0 { return nil, errors.New("ClamAV endpoint resolved to no addresses") }
	for _, address := range addresses {
		ip := address.IP
		if !ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
			return nil, fmt.Errorf("ClamAV endpoint resolved outside private address space: %s", ip)
		}
	}
	var lastErr error
	for _, address := range addresses {
		conn, dialErr := dialer.DialContext(ctx, "tcp", net.JoinHostPort(address.IP.String(), port))
		if dialErr == nil { return conn, nil }
		lastErr = dialErr
	}
	return nil, lastErr
}

func writeAll(writer io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := writer.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}
