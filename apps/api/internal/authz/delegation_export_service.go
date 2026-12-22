package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const MaxDelegationPDFExportRecords = 100
const delegationExportFailureAuditTimeout = 3 * time.Second

var (
	ErrDelegationExportUnavailable = errors.New("delegation export service is unavailable")
	ErrDelegationExportTooManyRecords = errors.New("delegation export exceeds the record limit; narrow the filters")
	ErrDelegationPDFRenderFailed = errors.New("delegation PDF rendering failed")
	ErrDelegationExportProjectionInvalid = errors.New("delegation history projection does not match the requested export scope")
)

type DelegationHistoryReader interface {
	ListVisible(context.Context, string, DelegationHistoryFilter) (DelegationHistoryPage, error)
}

type DelegationExportAuditRecorder interface {
	Record(context.Context, DelegationExportAuditRecord) (string, error)
}

type DelegationPDFDocument struct {
	GeneratedAt time.Time
	ActorUserID string
	Filter      DelegationHistoryFilter
	Items       []DelegationHistoryItem
}

type DelegationPDFRenderer interface {
	// Render must return a complete PDF or an error. Implementations must not
	// silently truncate records or text and must enforce their own bounded
	// in-memory rendering strategy.
	Render(context.Context, DelegationPDFDocument) ([]byte, error)
}

type DelegationExportResult struct {
	PDF       []byte
	AuditID   string
	FileName  string
}

type DelegationExportService struct {
	history  DelegationHistoryReader
	audit    DelegationExportAuditRecorder
	renderer DelegationPDFRenderer
	now      func() time.Time
}

func NewDelegationExportService(
	history DelegationHistoryReader,
	audit DelegationExportAuditRecorder,
	renderer DelegationPDFRenderer,
) (*DelegationExportService, error) {
	if history == nil || audit == nil || renderer == nil {
		return nil, ErrDelegationExportUnavailable
	}
	return &DelegationExportService{
		history: history,
		audit: audit,
		renderer: renderer,
		now: func() time.Time { return time.Now().UTC() },
	}, nil
}

// Export generates a bounded PDF from the exact read-model projection. The
// successful audit record is committed before PDF bytes are released to a
// caller. Any audit failure therefore fails closed.
func (s *DelegationExportService) Export(
	ctx context.Context,
	actorUserID string,
	filter DelegationHistoryFilter,
	requestID string,
) (DelegationExportResult, error) {
	var result DelegationExportResult
	if s == nil || s.history == nil || s.audit == nil || s.renderer == nil {
		return result, ErrDelegationExportUnavailable
	}
	actorUserID = strings.TrimSpace(actorUserID)
	filter.GrantPeriodID = strings.TrimSpace(filter.GrantPeriodID)
	filter.Status = strings.ToLower(strings.TrimSpace(filter.Status))
	if filter.Status == "" {
		filter.Status = "all"
	}
	if filter.GrantPeriodID == "" || !isUUIDLike(filter.GrantPeriodID) || !isUUIDLike(actorUserID) {
		return result, ErrInvalidDelegationHistoryFilter
	}
	filter.Limit = MaxDelegationPDFExportRecords
	filter.BeforeCreatedAt = nil
	filter.BeforeID = ""

	page, err := s.history.ListVisible(ctx, actorUserID, filter)
	if err != nil {
		if _, auditErr := s.recordFailure(ctx, actorUserID, filter, requestID); auditErr != nil {
			return result, fmt.Errorf("read delegation history and persist export failure audit: %w", auditErr)
		}
		return result, fmt.Errorf("read delegation history for export: %w", err)
	}
	if page.HasMore || len(page.Items) > MaxDelegationPDFExportRecords {
		_, auditErr := s.recordFailure(ctx, actorUserID, filter, requestID)
		if auditErr != nil {
			return result, fmt.Errorf("%w (audit failed: %v)", ErrDelegationExportTooManyRecords, auditErr)
		}
		return result, ErrDelegationExportTooManyRecords
	}
	if err := validateDelegationExportProjection(filter.GrantPeriodID, page.Items); err != nil {
		_, auditErr := s.recordFailure(ctx, actorUserID, filter, requestID)
		if auditErr != nil {
			return result, fmt.Errorf("%w (audit failed: %v)", ErrDelegationExportProjectionInvalid, auditErr)
		}
		return result, fmt.Errorf("%w: %v", ErrDelegationExportProjectionInvalid, err)
	}

	generatedAt := s.now().UTC()
	document := DelegationPDFDocument{
		GeneratedAt: generatedAt,
		ActorUserID: actorUserID,
		Filter: filter,
		Items: append([]DelegationHistoryItem(nil), page.Items...),
	}
	pdf, err := s.renderer.Render(ctx, document)
	if err != nil {
		_, auditErr := s.recordFailure(ctx, actorUserID, filter, requestID)
		if auditErr != nil {
			return result, fmt.Errorf("%w (audit failed: %v)", ErrDelegationPDFRenderFailed, auditErr)
		}
		return result, fmt.Errorf("%w: %v", ErrDelegationPDFRenderFailed, err)
	}
	if len(pdf) == 0 || len(pdf) > 8<<20 {
		_, auditErr := s.recordFailure(ctx, actorUserID, filter, requestID)
		if auditErr != nil {
			return result, fmt.Errorf("invalid PDF output and audit failed: %w", auditErr)
		}
		return result, ErrDelegationPDFRenderFailed
	}
	auditID, err := s.record(ctx, actorUserID, filter, "success", len(page.Items), requestID)
	if err != nil {
		return result, fmt.Errorf("delegation export audit is required before returning PDF: %w", err)
	}
	return DelegationExportResult{
		PDF: pdf,
		AuditID: auditID,
		FileName: "riwayat-delegasi-" + filter.GrantPeriodID + ".pdf",
	}, nil
}

// recordFailure detaches only failure-audit persistence from request cancellation.
// The short deadline prevents audit recovery from extending the request indefinitely.
func (s *DelegationExportService) recordFailure(
	ctx context.Context,
	actorUserID string,
	filter DelegationHistoryFilter,
	requestID string,
) (string, error) {
	auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), delegationExportFailureAuditTimeout)
	defer cancel()
	return s.record(auditCtx, actorUserID, filter, "failure", 0, requestID)
}

func (s *DelegationExportService) record(
	ctx context.Context,
	actorUserID string,
	filter DelegationHistoryFilter,
	outcome string,
	resultCount int,
	requestID string,
) (string, error) {
	return s.audit.Record(ctx, DelegationExportAuditRecord{
		ActorUserID: actorUserID,
		GrantPeriodID: filter.GrantPeriodID,
		StatusFilter: filter.Status,
		CreatedFrom: filter.CreatedFrom,
		CreatedUntil: filter.CreatedUntil,
		Outcome: outcome,
		ResultCount: resultCount,
		RequestID: requestID,
	})
}

type SQLDelegationExportAuditRecorder struct {
	DB *sql.DB
}

func (r SQLDelegationExportAuditRecorder) Record(
	ctx context.Context,
	record DelegationExportAuditRecord,
) (string, error) {
	if r.DB == nil {
		return "", ErrDelegationUnavailable
	}
	return RecordDelegationExportAttempt(ctx, r.DB, record)
}

func validateDelegationExportProjection(grantPeriodID string, items []DelegationHistoryItem) error {
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		id := strings.TrimSpace(item.ID)
		if !isUUIDLike(id) || !strings.EqualFold(strings.TrimSpace(item.GrantPeriodID), grantPeriodID) {
			return errors.New("delegation ID or original grant period is invalid")
		}
		if _, exists := seen[id]; exists {
			return errors.New("delegation history contains a duplicate record")
		}
		seen[id] = struct{}{}
		switch item.Status {
		case "active", "scheduled", "expired", "revoked", "period_closed":
		default:
			return errors.New("delegation status is invalid")
		}
	}
	return nil
}
