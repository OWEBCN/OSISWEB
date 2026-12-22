package authz

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeDelegationHistoryReader struct {
	page DelegationHistoryPage
	err  error
	filter DelegationHistoryFilter
	actor string
	cancel context.CancelFunc
}

func (f *fakeDelegationHistoryReader) ListVisible(_ context.Context, actor string, filter DelegationHistoryFilter) (DelegationHistoryPage, error) {
	f.actor, f.filter = actor, filter
	if f.cancel != nil { f.cancel() }
	return f.page, f.err
}

type fakeDelegationExportAudit struct {
	records []DelegationExportAuditRecord
	err error
	ctxErr error
}

func (f *fakeDelegationExportAudit) Record(ctx context.Context, record DelegationExportAuditRecord) (string, error) {
	f.records = append(f.records, record)
	f.ctxErr = ctx.Err()
	if f.err != nil {
		return "", f.err
	}
	return "audit-event-id", nil
}

type fakeDelegationPDFRenderer struct {
	document DelegationPDFDocument
	pdf []byte
	err error
}

func (f *fakeDelegationPDFRenderer) Render(_ context.Context, document DelegationPDFDocument) ([]byte, error) {
	f.document = document
	return f.pdf, f.err
}

const exportActorID = "00000000-0000-4000-8000-000000000011"
const exportPeriodID = "00000000-0000-4000-8000-000000000022"

func TestDelegationExportUsesVisibleProjectionAndAuditsBeforeReturningPDF(t *testing.T) {
	history := &fakeDelegationHistoryReader{
		page: DelegationHistoryPage{Items: []DelegationHistoryItem{{ID: "00000000-0000-4000-8000-000000000033", GrantPeriodID: exportPeriodID, Status: "active"}}, HasMore: false},
	}
	audit := &fakeDelegationExportAudit{}
	renderer := &fakeDelegationPDFRenderer{pdf: []byte("%PDF-1.7 test")}
	service, err := NewDelegationExportService(history, audit, renderer)
	if err != nil {
		t.Fatalf("NewDelegationExportService: %v", err)
	}
	result, err := service.Export(context.Background(), exportActorID, DelegationHistoryFilter{
		GrantPeriodID: exportPeriodID,
		Status: "ACTIVE",
		Limit: 1,
		BeforeID: "00000000-0000-4000-8000-000000000099",
		BeforeCreatedAt: ptrTime(time.Now().UTC()),
	}, "request-123")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if string(result.PDF) != "%PDF-1.7 test" || result.AuditID != "audit-event-id" {
		t.Fatalf("unexpected export result: %+v", result)
	}
	if history.filter.Limit != MaxDelegationPDFExportRecords || history.filter.BeforeID != "" ||
		history.filter.Status != "active" || history.actor != exportActorID {
		t.Fatalf("export did not normalize and bound history query: %+v", history)
	}
	if len(renderer.document.Items) != 1 || renderer.document.ActorUserID != exportActorID {
		t.Fatalf("renderer did not receive exact visible projection: %+v", renderer.document)
	}
	if len(audit.records) != 1 || audit.records[0].Outcome != "success" || audit.records[0].ResultCount != 1 {
		t.Fatalf("successful export was not audited: %+v", audit.records)
	}
}

func TestDelegationExportFailsClosedWhenAuditWriteFails(t *testing.T) {
	history := &fakeDelegationHistoryReader{page: DelegationHistoryPage{}}
	audit := &fakeDelegationExportAudit{err: errors.New("audit unavailable")}
	renderer := &fakeDelegationPDFRenderer{pdf: []byte("%PDF-1.7 test")}
	service, err := NewDelegationExportService(history, audit, renderer)
	if err != nil {
		t.Fatalf("NewDelegationExportService: %v", err)
	}
	result, err := service.Export(context.Background(), exportActorID, DelegationHistoryFilter{
		GrantPeriodID: exportPeriodID,
		Status: "all",
	}, "request-456")
	if err == nil {
		t.Fatal("expected audit failure")
	}
	if len(result.PDF) != 0 {
		t.Fatal("PDF bytes must not be returned when audit persistence fails")
	}
	if len(audit.records) != 1 || audit.records[0].Outcome != "success" {
		t.Fatalf("expected successful render attempt to be recorded before fail-closed response: %+v", audit.records)
	}
}

func TestDelegationExportRejectsOverflowAndRenderFailure(t *testing.T) {
	history := &fakeDelegationHistoryReader{page: DelegationHistoryPage{HasMore: true}}
	audit := &fakeDelegationExportAudit{}
	renderer := &fakeDelegationPDFRenderer{pdf: []byte("%PDF-1.7 test")}
	service, err := NewDelegationExportService(history, audit, renderer)
	if err != nil {
		t.Fatalf("NewDelegationExportService: %v", err)
	}
	_, err = service.Export(context.Background(), exportActorID, DelegationHistoryFilter{GrantPeriodID: exportPeriodID}, "")
	if !errors.Is(err, ErrDelegationExportTooManyRecords) {
		t.Fatalf("expected bounded export error, got %v", err)
	}
	if len(audit.records) != 1 || audit.records[0].Outcome != "failure" {
		t.Fatalf("overflow attempt was not audited as failure: %+v", audit.records)
	}

	history.page = DelegationHistoryPage{}
	audit.records = nil
	renderer.err = errors.New("font encoding failed")
	_, err = service.Export(context.Background(), exportActorID, DelegationHistoryFilter{GrantPeriodID: exportPeriodID}, "")
	if !errors.Is(err, ErrDelegationPDFRenderFailed) {
		t.Fatalf("expected renderer failure, got %v", err)
	}
	if len(audit.records) != 1 || audit.records[0].Outcome != "failure" {
		t.Fatalf("render failure was not audited: %+v", audit.records)
	}
}

func ptrTime(value time.Time) *time.Time { return &value }


func TestDelegationExportAuditsHistoryFailureAndRejectsOversizedPDF(t *testing.T) {
	history := &fakeDelegationHistoryReader{err: errors.New("history query failed")}
	audit := &fakeDelegationExportAudit{}
	renderer := &fakeDelegationPDFRenderer{pdf: []byte("%PDF-1.7 test")}
	service, err := NewDelegationExportService(history, audit, renderer)
	if err != nil {
		t.Fatalf("NewDelegationExportService: %v", err)
	}
	_, err = service.Export(context.Background(), exportActorID, DelegationHistoryFilter{
		GrantPeriodID: exportPeriodID,
		Status: "all",
	}, "request-history-failure")
	if err == nil {
		t.Fatal("expected history query failure")
	}
	if len(audit.records) != 1 || audit.records[0].Outcome != "failure" {
		t.Fatalf("history query failure was not audited: %+v", audit.records)
	}

	history.err = nil
	history.page = DelegationHistoryPage{}
	audit.records = nil
	renderer.pdf = make([]byte, (8 << 20)+1)
	_, err = service.Export(context.Background(), exportActorID, DelegationHistoryFilter{
		GrantPeriodID: exportPeriodID,
		Status: "all",
	}, "request-oversized-pdf")
	if err == nil {
		t.Fatal("expected oversized PDF rejection")
	}
	if len(audit.records) != 1 || audit.records[0].Outcome != "failure" {
		t.Fatalf("oversized PDF failure was not audited: %+v", audit.records)
	}
}

func TestDelegationExportFailureAuditSurvivesRequestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	history := &fakeDelegationHistoryReader{err: errors.New("query interrupted"), cancel: cancel}
	audit := &fakeDelegationExportAudit{}
	renderer := &fakeDelegationPDFRenderer{pdf: []byte("%PDF-1.7 test")}
	service, err := NewDelegationExportService(history, audit, renderer)
	if err != nil { t.Fatalf("NewDelegationExportService: %v", err) }

	_, err = service.Export(ctx, exportActorID, DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"}, "request-cancelled")
	if err == nil { t.Fatal("expected history query failure") }
	if len(audit.records) != 1 || audit.records[0].Outcome != "failure" {
		t.Fatalf("cancelled request failure was not audited: %+v", audit.records)
	}
	if audit.ctxErr != nil {
		t.Fatalf("failure audit inherited cancelled request context: %v", audit.ctxErr)
	}
}

func TestDelegationExportRejectsCrossPeriodAndDuplicateProjection(t *testing.T) {
	for name, items := range map[string][]DelegationHistoryItem{
		"cross-period": {{
			ID: "00000000-0000-4000-8000-000000000033",
			GrantPeriodID: "00000000-0000-4000-8000-000000000044",
			Status: "active",
		}},
		"duplicate": {
			{ID: "00000000-0000-4000-8000-000000000033", GrantPeriodID: exportPeriodID, Status: "active"},
			{ID: "00000000-0000-4000-8000-000000000033", GrantPeriodID: exportPeriodID, Status: "active"},
		},
		"unknown-status": {{
			ID: "00000000-0000-4000-8000-000000000033",
			GrantPeriodID: exportPeriodID,
			Status: "unknown",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			history := &fakeDelegationHistoryReader{page: DelegationHistoryPage{Items: items}}
			audit := &fakeDelegationExportAudit{}
			renderer := &fakeDelegationPDFRenderer{pdf: []byte("%PDF-1.7 test")}
			service, err := NewDelegationExportService(history, audit, renderer)
			if err != nil { t.Fatalf("NewDelegationExportService: %v", err) }
			result, err := service.Export(context.Background(), exportActorID, DelegationHistoryFilter{
				GrantPeriodID: exportPeriodID,
				Status: "all",
			}, "request-invalid-projection")
			if !errors.Is(err, ErrDelegationExportProjectionInvalid) {
				t.Fatalf("expected projection validation failure, got result=%+v err=%v", result, err)
			}
			if len(result.PDF) != 0 || len(renderer.document.Items) != 0 {
				t.Fatal("invalid projection must not reach PDF renderer or return bytes")
			}
			if len(audit.records) != 1 || audit.records[0].Outcome != "failure" {
				t.Fatalf("invalid projection failure was not audited: %+v", audit.records)
			}
		})
	}
}
