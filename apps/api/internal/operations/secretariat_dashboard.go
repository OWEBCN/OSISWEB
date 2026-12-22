package operations

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type secretariatQueueItem struct {
	ID string `json:"id"`
	Code string `json:"code"`
	Title string `json:"title"`
	DivisionName *string `json:"division_name"`
	WorkflowStatus string `json:"workflow_status"`
	StartsOn *string `json:"starts_on"`
	EndsOn *string `json:"ends_on"`
	RequiredTotal int `json:"required_total"`
	RequiredAccepted int `json:"required_accepted"`
	RequiredComplete bool `json:"required_complete"`
	OverdueChecklistItems int `json:"overdue_checklist_items"`
	NextChecklistDueOn *string `json:"next_checklist_due_on"`
	UpdatedAt string `json:"updated_at"`
}

func (h *Handler) getSecretariatOverview(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	page := 1
	pageSize := 25
	if raw := strings.TrimSpace(r.URL.Query().Get("page")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 10000 {
			writeOperationsError(w, http.StatusBadRequest)
			return
		}
		page = value
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("page_size")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			writeOperationsError(w, http.StatusBadRequest)
			return
		}
		pageSize = value
	}
	queue := strings.TrimSpace(r.URL.Query().Get("queue"))
	if queue == "" {
		queue = "all"
	}
	if queue != "all" && queue != "admin_review" && queue != "decision" && queue != "changes_requested" && queue != "incomplete" && queue != "not_initialized" && queue != "overdue" {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	offset := (page - 1) * pageSize
	if offset < 0 || offset > 100000 {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}

	var summary struct {
		TotalProkers int `json:"total_prokers"`
		AwaitingAdminReview int `json:"awaiting_admin_review"`
		AwaitingDecision int `json:"awaiting_decision"`
		ChangesRequested int `json:"changes_requested"`
		IncompleteChecklists int `json:"incomplete_checklists"`
		ChecklistsNotInitialized int `json:"checklists_not_initialized"`
		OverdueChecklistItems int `json:"overdue_checklist_items"`
	}
	err := h.db.QueryRowContext(r.Context(), `
		SELECT COUNT(*)::int,
		       COUNT(*) FILTER (WHERE p.workflow_status='submitted')::int,
		       COUNT(*) FILTER (WHERE p.workflow_status='admin_reviewed')::int,
		       COUNT(*) FILTER (WHERE p.workflow_status='changes_requested')::int,
		       COUNT(*) FILTER (WHERE COALESCE(c.required_total,0)>COALESCE(c.required_accepted,0))::int,
		       COUNT(*) FILTER (WHERE COALESCE(c.required_total,0)=0)::int,
		       COALESCE(SUM(COALESCE(c.overdue_items,0)),0)::int
		FROM operations.prokers p
		LEFT JOIN (
			SELECT proker_id,
			       COUNT(*) FILTER (WHERE is_required)::int AS required_total,
			       COUNT(*) FILTER (WHERE is_required AND status='accepted')::int AS required_accepted,
			       COUNT(*) FILTER (WHERE is_required AND status<>'accepted' AND due_on<CURRENT_DATE)::int AS overdue_items
			FROM operations.proker_checklist_items
			WHERE period_id=$1::uuid
			GROUP BY proker_id
		) c ON c.proker_id=p.id
		WHERE p.period_id=$1::uuid
	`, scope.PeriodID).Scan(
		&summary.TotalProkers, &summary.AwaitingAdminReview, &summary.AwaitingDecision,
		&summary.ChangesRequested, &summary.IncompleteChecklists, &summary.ChecklistsNotInitialized, &summary.OverdueChecklistItems,
	)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	var filteredTotal int
	err = h.db.QueryRowContext(r.Context(), `
		SELECT COUNT(*)::int
		FROM operations.prokers p
		LEFT JOIN (
			SELECT proker_id,
			       COUNT(*) FILTER (WHERE is_required)::int AS required_total,
			       COUNT(*) FILTER (WHERE is_required AND status='accepted')::int AS required_accepted,
			       COUNT(*) FILTER (WHERE is_required AND status<>'accepted' AND due_on<CURRENT_DATE)::int AS overdue_items
			FROM operations.proker_checklist_items
			WHERE period_id=$1::uuid
			GROUP BY proker_id
		) c ON c.proker_id=p.id
		WHERE p.period_id=$1::uuid
		  AND ($2='all'
		    OR ($2='admin_review' AND p.workflow_status='submitted')
		    OR ($2='decision' AND p.workflow_status='admin_reviewed')
		    OR ($2='changes_requested' AND p.workflow_status='changes_requested')
		    OR ($2='incomplete' AND COALESCE(c.required_total,0)>COALESCE(c.required_accepted,0))
		    OR ($2='not_initialized' AND COALESCE(c.required_total,0)=0)
		    OR ($2='overdue' AND COALESCE(c.overdue_items,0)>0))
	`, scope.PeriodID, queue).Scan(&filteredTotal)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT p.id::text,p.code,p.title,d.name,p.workflow_status,p.starts_on::text,p.ends_on::text,
		       COALESCE(c.required_total,0),COALESCE(c.required_accepted,0),
		       COALESCE(c.required_total,0)>0 AND COALESCE(c.required_total,0)=COALESCE(c.required_accepted,0),
		       COALESCE(c.overdue_items,0),c.next_due_on::text,
		       to_char(p.updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.prokers p
		LEFT JOIN organization.divisions d ON d.id=p.division_id AND d.period_id=p.period_id
		LEFT JOIN (
			SELECT proker_id,
			       COUNT(*) FILTER (WHERE is_required)::int AS required_total,
			       COUNT(*) FILTER (WHERE is_required AND status='accepted')::int AS required_accepted,
			       COUNT(*) FILTER (WHERE is_required AND status<>'accepted' AND due_on<CURRENT_DATE)::int AS overdue_items,
			       MIN(due_on) FILTER (WHERE is_required AND status<>'accepted' AND due_on>=CURRENT_DATE) AS next_due_on
			FROM operations.proker_checklist_items
			WHERE period_id=$1::uuid
			GROUP BY proker_id
		) c ON c.proker_id=p.id
		WHERE p.period_id=$1::uuid
		  AND ($2='all'
		    OR ($2='admin_review' AND p.workflow_status='submitted')
		    OR ($2='decision' AND p.workflow_status='admin_reviewed')
		    OR ($2='changes_requested' AND p.workflow_status='changes_requested')
		    OR ($2='incomplete' AND COALESCE(c.required_total,0)>COALESCE(c.required_accepted,0))
		    OR ($2='not_initialized' AND COALESCE(c.required_total,0)=0)
		    OR ($2='overdue' AND COALESCE(c.overdue_items,0)>0))
		ORDER BY
		  CASE p.workflow_status WHEN 'submitted' THEN 0 WHEN 'admin_reviewed' THEN 1 WHEN 'changes_requested' THEN 2 ELSE 3 END,
		  p.updated_at DESC,p.code ASC
		LIMIT $3 OFFSET $4
	`, scope.PeriodID, queue, pageSize, offset)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	items := make([]secretariatQueueItem, 0, pageSize)
	for rows.Next() {
		var item secretariatQueueItem
		var division, startsOn, endsOn, nextDue sql.NullString
		if err := rows.Scan(&item.ID,&item.Code,&item.Title,&division,&item.WorkflowStatus,&startsOn,&endsOn,
			&item.RequiredTotal,&item.RequiredAccepted,&item.RequiredComplete,&item.OverdueChecklistItems,&nextDue,&item.UpdatedAt); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		if division.Valid { item.DivisionName=&division.String }
		if startsOn.Valid { item.StartsOn=&startsOn.String }
		if endsOn.Valid { item.EndsOn=&endsOn.String }
		if nextDue.Valid { item.NextChecklistDueOn=&nextDue.String }
		items=append(items,item)
	}
	if err := rows.Err(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeOperationsJSON(w,http.StatusOK,map[string]any{
		"period_id":scope.PeriodID,
		"summary":summary,
		"items":items,
		"pagination":map[string]int{"page":page,"page_size":pageSize,"returned":len(items),"offset":offset,"total":filteredTotal,"total_pages":(filteredTotal+pageSize-1)/pageSize},
		"queue":queue,
	})
}
