// Package evidencescan defines the fail-closed boundary for scanning private
// financial evidence. Provider-specific adapters must implement Scanner.
package evidencescan

import (
	"context"
	"errors"
	"fmt"
	"io"
)

type Verdict string

const (
	VerdictClean    Verdict = "clean"
	VerdictRejected Verdict = "rejected"
)

var (
	ErrScannerUnavailable = errors.New("evidence malware scanner is unavailable")
	ErrInvalidInput       = errors.New("evidence scan requires a context and content reader")
	ErrInvalidVerdict     = errors.New("evidence scanner returned an invalid verdict")
)

// Scanner inspects the complete content stream. Implementations must return
// VerdictClean only after a successful, complete scan. A timeout, transport
// failure, unsupported format, or incomplete scan must be returned as an error.
type Scanner interface {
	Scan(ctx context.Context, content io.Reader) (Verdict, error)
}

// Run invokes a configured scanner and validates its result. It deliberately
// has no clean fallback: unavailable scanners, scan errors, cancellation, and
// unknown verdicts never produce VerdictClean. A valid rejection is returned
// as VerdictRejected with a nil error so callers can persist that terminal state.
func Run(ctx context.Context, scanner Scanner, content io.Reader) (Verdict, error) {
	if scanner == nil {
		return "", ErrScannerUnavailable
	}
	if ctx == nil || content == nil {
		return "", ErrInvalidInput
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("evidence scan context: %w", err)
	}

	verdict, err := scanner.Scan(ctx, content)
	if err != nil {
		return "", fmt.Errorf("evidence malware scan failed: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("evidence scan context: %w", err)
	}

	switch verdict {
	case VerdictClean, VerdictRejected:
		return verdict, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidVerdict, verdict)
	}
}
