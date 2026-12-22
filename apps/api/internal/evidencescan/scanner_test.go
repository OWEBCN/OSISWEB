package evidencescan

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

type testScanner struct {
	verdict Verdict
	err     error
}

func (s testScanner) Scan(_ context.Context, _ io.Reader) (Verdict, error) {
	return s.verdict, s.err
}

func TestRunReturnsCleanOnlyAfterSuccessfulScan(t *testing.T) {
	got, err := Run(context.Background(), testScanner{verdict: VerdictClean}, strings.NewReader("pdf bytes"))
	if err != nil || got != VerdictClean {
		t.Fatalf("Run() = (%q, %v), want clean, nil", got, err)
	}
}

func TestRunPreservesRejectedVerdict(t *testing.T) {
	got, err := Run(context.Background(), testScanner{verdict: VerdictRejected}, strings.NewReader("malware"))
	if err != nil || got != VerdictRejected {
		t.Fatalf("Run() = (%q, %v), want rejected, nil", got, err)
	}
}

func TestRunFailsClosed(t *testing.T) {
	scanErr := errors.New("scanner timeout")
	cases := []struct {
		name    string
		scanner Scanner
		wantErr error
	}{
		{name: "unavailable", scanner: nil, wantErr: ErrScannerUnavailable},
		{name: "scanner error", scanner: testScanner{err: scanErr}, wantErr: scanErr},
		{name: "unknown verdict", scanner: testScanner{verdict: "maybe"}, wantErr: ErrInvalidVerdict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Run(context.Background(), tc.scanner, strings.NewReader("content"))
			if err == nil || !errors.Is(err, tc.wantErr) {
				t.Fatalf("Run() error = %v, want errors.Is(_, %v)", err, tc.wantErr)
			}
			if got == VerdictClean {
				t.Fatal("failed scan must never return clean")
			}
		})
	}
}

func TestRunRejectsInvalidInputs(t *testing.T) {
	if _, err := Run(nil, testScanner{verdict: VerdictClean}, strings.NewReader("x")); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("nil context error = %v, want ErrInvalidInput", err)
	}
	if _, err := Run(context.Background(), testScanner{verdict: VerdictClean}, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("nil reader error = %v, want ErrInvalidInput", err)
	}
}

func TestRunHonorsCanceledContextBeforeAndAfterScan(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := Run(ctx, testScanner{verdict: VerdictClean}, strings.NewReader("x")); err == nil || got == VerdictClean {
		t.Fatalf("pre-canceled Run() = (%q, %v), want error and no clean verdict", got, err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	cancellingScanner := scannerCancelFunc(func(ctx context.Context, _ io.Reader) (Verdict, error) {
		cancel()
		return VerdictClean, nil
	})
	if got, err := Run(ctx, cancellingScanner, strings.NewReader("x")); err == nil || got == VerdictClean {
		t.Fatalf("canceled-during-scan Run() = (%q, %v), want error and no clean verdict", got, err)
	}
}

type scannerCancelFunc func(context.Context, io.Reader) (Verdict, error)

func (f scannerCancelFunc) Scan(ctx context.Context, r io.Reader) (Verdict, error) {
	return f(ctx, r)
}
