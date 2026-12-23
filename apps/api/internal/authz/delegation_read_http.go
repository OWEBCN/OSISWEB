package authz

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type delegationReadAuditWriter interface {
	Write(context.Context, auditlog.Event) error
}

type DelegationReadHTTPHandler struct {
	auth    *DelegationHTTPHandler
	history *DelegationHistoryService
	export  *DelegationExportService
	audit   delegationReadAuditWriter
}

func NewDelegationReadHTTPHandler(
	auth *DelegationHTTPHandler,
	history *DelegationHistoryService,
	export *DelegationExportService,
) (*DelegationReadHTTPHandler, error) {
	if auth == nil || history == nil || export == nil {
		return nil, ErrDelegationUnavailable
	}
	return &DelegationReadHTTPHandler{auth: auth, history: history, export: export, audit: auditlog.NewWriter(auth.db)}, nil
}

// HistoryHandler returns an authenticated, private read handler. It is
// intentionally not registered with the application router until the
// production database trust-boundary and permission gates have passed.
func (h *DelegationReadHTTPHandler) HistoryHandler() http.Handler {
	return h.auth.originWrap(http.HandlerFunc(h.historyPage))
}

// ExportHandler returns an authenticated PDF handler. Export audit persistence
// must succeed inside DelegationExportService before any PDF bytes are written.
func (h *DelegationReadHTTPHandler) ExportHandler() http.Handler {
	return h.auth.originWrap(http.HandlerFunc(h.exportPDF))
}

func (h *DelegationReadHTTPHandler) historyPage(w http.ResponseWriter, r *http.Request) {
	setDelegationPrivateResponseHeaders(w)
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeDelegationHTTPError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	principal, err := h.auth.authenticate(r)
	if err != nil {
		if isDelegationAuthenticationDenial(err) && h.recordDeniedAudit(r, "", "authn.delegation_history.authentication_failed", "authentication_required") != nil {
			writeDelegationHTTPError(w, http.StatusServiceUnavailable, "delegation history is temporarily unavailable")
			return
		}
		writeDelegationAuthenticationError(w, err)
		return
	}
	filter, err := parseDelegationReadFilter(r, true, false)
	if err != nil {
		if h.recordDeniedAudit(r, principal.UserID, "authz.delegation_history.denied", "invalid_filter") != nil {
			writeDelegationHTTPError(w, http.StatusServiceUnavailable, "delegation history is temporarily unavailable")
			return
		}
		writeDelegationHTTPError(w, http.StatusBadRequest, "invalid history filter")
		return
	}
	page, err := h.history.ListVisible(r.Context(), principal.UserID, filter)
	if err != nil {
		if errors.Is(err, ErrInvalidDelegationHistoryFilter) {
			if h.recordDeniedAudit(r, principal.UserID, "authz.delegation_history.denied", "invalid_filter") != nil {
				writeDelegationHTTPError(w, http.StatusServiceUnavailable, "delegation history is temporarily unavailable")
				return
			}
			writeDelegationHTTPError(w, http.StatusBadRequest, "invalid history filter")
			return
		}
		if errors.Is(err, ErrDelegationHistoryEventsExceeded) {
			writeDelegationHTTPError(w, http.StatusUnprocessableEntity, "history page exceeds the bounded event limit")
			return
		}
		writeDelegationHTTPError(w, http.StatusServiceUnavailable, "delegation history is temporarily unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(page); err != nil {
		// Headers are already committed; do not expose internal database details.
		return
	}
}

func (h *DelegationReadHTTPHandler) exportPDF(w http.ResponseWriter, r *http.Request) {
	setDelegationPrivateResponseHeaders(w)
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeDelegationHTTPError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	principal, err := h.auth.authenticate(r)
	if err != nil {
		if isDelegationAuthenticationDenial(err) && h.recordDeniedAudit(r, "", "authn.delegation_export.authentication_failed", "authentication_required") != nil {
			writeDelegationHTTPError(w, http.StatusServiceUnavailable, "delegation export is temporarily unavailable")
			return
		}
		writeDelegationAuthenticationError(w, err)
		return
	}
	filter, err := parseDelegationReadFilter(r, false, true)
	if err != nil {
		if h.recordDeniedAudit(r, principal.UserID, "authz.delegation_export.denied", "invalid_filter") != nil {
			writeDelegationHTTPError(w, http.StatusServiceUnavailable, "delegation export is temporarily unavailable")
			return
		}
		writeDelegationHTTPError(w, http.StatusBadRequest, "invalid export filter")
		return
	}
	requestID := auditlog.RequestMetadataFromContext(r.Context()).RequestID
	if requestID == "" {
		requestID, err = newDelegationExportRequestID()
	}
	if err != nil {
		writeDelegationHTTPError(w, http.StatusServiceUnavailable, "delegation export is temporarily unavailable")
		return
	}
	result, err := h.export.Export(r.Context(), principal.UserID, filter, requestID)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidDelegationHistoryFilter):
			if h.recordDeniedAudit(r, principal.UserID, "authz.delegation_export.denied", "invalid_filter") != nil {
				writeDelegationHTTPError(w, http.StatusServiceUnavailable, "delegation export is temporarily unavailable")
				return
			}
			writeDelegationHTTPError(w, http.StatusBadRequest, "invalid export filter")
		case errors.Is(err, ErrDelegationExportTooManyRecords), errors.Is(err, ErrDelegationHistoryEventsExceeded):
			writeDelegationHTTPError(w, http.StatusUnprocessableEntity, "export exceeds a bounded result limit; narrow the filters")
		default:
			writeDelegationHTTPError(w, http.StatusServiceUnavailable, "delegation export is temporarily unavailable")
		}
		return
	}
	if len(result.PDF) == 0 || len(result.PDF) > MaxDelegationPDFOutputBytes ||
		result.AuditID == "" || result.FileName != "riwayat-delegasi-"+filter.GrantPeriodID+".pdf" {
		writeDelegationHTTPError(w, http.StatusServiceUnavailable, "delegation export is temporarily unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", result.FileName))
	w.Header().Set("Content-Length", strconv.Itoa(len(result.PDF)))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result.PDF)
}

func isDelegationAuthenticationDenial(err error) bool {
	return errors.Is(err, session.ErrUnauthenticated) || errors.Is(err, session.ErrInvalidToken)
}

func (h *DelegationReadHTTPHandler) recordDeniedAudit(r *http.Request, actorUserID, action, reason string) error {
	if h.audit == nil {
		return errors.New("delegation read audit writer is unavailable")
	}
	ctx := r.Context()
	if actorUserID != "" {
		ctx = auditlog.WithActor(ctx, auditlog.Actor{UserID: actorUserID, Type: auditlog.ActorUser})
	}
	event := auditlog.EventFromContext(ctx, action, auditlog.OutcomeDenied)
	event.ReasonCode = reason
	return h.audit.Write(ctx, event)
}

func setDelegationPrivateResponseHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func parseDelegationReadFilter(r *http.Request, allowCursor bool, requirePeriod bool) (DelegationHistoryFilter, error) {
	var filter DelegationHistoryFilter
	query, queryErr := url.ParseQuery(r.URL.RawQuery)
	if queryErr != nil {
		return filter, ErrInvalidDelegationHistoryFilter
	}
	allowed := map[string]bool{
		"grant_period_id": true,
		"status": true,
		"created_from": true,
		"created_until": true,
	}
	if allowCursor {
		allowed["limit"] = true
		allowed["before_created_at"] = true
		allowed["before_id"] = true
	}
	for key, values := range query {
		if !allowed[key] || len(values) != 1 || strings.TrimSpace(values[0]) == "" {
			return filter, ErrInvalidDelegationHistoryFilter
		}
	}
	filter.GrantPeriodID = strings.TrimSpace(query.Get("grant_period_id"))
	filter.Status = strings.ToLower(strings.TrimSpace(query.Get("status")))
	if filter.Status == "" {
		filter.Status = "all"
	}
	switch filter.Status {
	case "all", "active", "scheduled", "expired", "revoked", "period_closed":
	default:
		return filter, ErrInvalidDelegationHistoryFilter
	}
	if filter.GrantPeriodID != "" && !isUUIDLike(filter.GrantPeriodID) {
		return filter, ErrInvalidDelegationHistoryFilter
	}
	var err error
	if filter.CreatedFrom, err = parseOptionalDelegationTime(query.Get("created_from")); err != nil {
		return filter, ErrInvalidDelegationHistoryFilter
	}
	if filter.CreatedUntil, err = parseOptionalDelegationTime(query.Get("created_until")); err != nil {
		return filter, ErrInvalidDelegationHistoryFilter
	}
	if filter.CreatedFrom != nil && filter.CreatedUntil != nil && !filter.CreatedUntil.After(*filter.CreatedFrom) {
		return filter, ErrInvalidDelegationHistoryFilter
	}
	if allowCursor {
		filter.Limit = DefaultDelegationHistoryPageSize
		if values, exists := query["limit"]; exists {
			raw := values[0]
			if raw == "" {
				return filter, ErrInvalidDelegationHistoryFilter
			}
			filter.Limit, err = strconv.Atoi(raw)
			if err != nil || filter.Limit < 1 || filter.Limit > MaxDelegationHistoryPageSize {
				return filter, ErrInvalidDelegationHistoryFilter
			}
		}
		if raw := query.Get("before_created_at"); raw != "" {
			filter.BeforeCreatedAt, err = parseOptionalDelegationTime(raw)
			if err != nil || filter.BeforeCreatedAt == nil {
				return filter, ErrInvalidDelegationHistoryFilter
			}
		}
		filter.BeforeID = strings.TrimSpace(query.Get("before_id"))
		if filter.BeforeID != "" && !isUUIDLike(filter.BeforeID) {
			return filter, ErrInvalidDelegationHistoryFilter
		}
		if (filter.BeforeCreatedAt == nil) != (filter.BeforeID == "") {
			return filter, ErrInvalidDelegationHistoryFilter
		}
	}
	if requirePeriod && !isUUIDLike(filter.GrantPeriodID) {
		return filter, ErrInvalidDelegationHistoryFilter
	}
	return filter, nil
}

func parseOptionalDelegationTime(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	value, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return nil, err
	}
	value = value.UTC()
	return &value, nil
}

func newDelegationExportRequestID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}
