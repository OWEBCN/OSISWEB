package operations

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type taskRequest struct {
	Title string `json:"title"`
	Description string `json:"description"`
	AssigneeMembershipID *string `json:"assignee_membership_id"`
	Priority string `json:"priority"`
	Status string `json:"status"`
	ProgressPercent int `json:"progress_percent"`
	DueAt *string `json:"due_at"`
	ExpectedUpdatedAt string `json:"expected_updated_at,omitempty"`
}

type taskResponse struct {
	ID string `json:"id"`
	ProkerID string `json:"proker_id"`
	PeriodID string `json:"period_id"`
	Title string `json:"title"`
	Description string `json:"description"`
	AssigneeMembershipID *string `json:"assignee_membership_id"`
	Priority string `json:"priority"`
	Status string `json:"status"`
	ProgressPercent int `json:"progress_percent"`
	DueAt *string `json:"due_at"`
	CompletedAt *string `json:"completed_at"`
	UpdatedAt string `json:"updated_at"`
}

func (h *Handler) listProkerTasks(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text,proker_id::text,period_id::text,title,description,
		       assignee_membership_id::text,priority,status,progress_percent,
		       to_char(due_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       to_char(completed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.tasks WHERE proker_id=$1::uuid
		ORDER BY due_at NULLS LAST,created_at,id
	`, scope.ProjectID)
	if err != nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer rows.Close()
	items:=make([]taskResponse,0)
	for rows.Next() {
		var item taskResponse
		var assignee,dueAt,completedAt sql.NullString
		if err:=rows.Scan(&item.ID,&item.ProkerID,&item.PeriodID,&item.Title,&item.Description,
			&assignee,&item.Priority,&item.Status,&item.ProgressPercent,&dueAt,&completedAt,&item.UpdatedAt); err!=nil {
			writeOperationsError(w,http.StatusServiceUnavailable); return
		}
		if assignee.Valid { item.AssigneeMembershipID=&assignee.String }
		if dueAt.Valid { item.DueAt=&dueAt.String }
		if completedAt.Valid { item.CompletedAt=&completedAt.String }
		items=append(items,item)
	}
	if err:=rows.Err(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items})
}

func (h *Handler) createProkerTask(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	if !ok || scope.Type!=authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	var request taskRequest
	if !decodeTaskRequest(w,r,&request) { return }
	request.Title=strings.TrimSpace(request.Title)
	request.Description=strings.TrimSpace(request.Description)
	request.Priority=strings.TrimSpace(request.Priority)
	if request.Title=="" || len(request.Title)>180 || len(request.Description)>10000 ||
		(request.Priority!="low" && request.Priority!="normal" && request.Priority!="high" && request.Priority!="urgent") ||
		(request.AssigneeMembershipID!=nil && !validOperationsUUID(strings.TrimSpace(*request.AssigneeMembershipID))) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	dueAt,err:=parseOptionalTimestamp(request.DueAt)
	if err!=nil { writeOperationsError(w,http.StatusBadRequest); return }
	event:=auditlog.EventFromContext(r.Context(),"operations.task.created",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable})
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	var periodID string
	err=tx.QueryRowContext(r.Context(),`SELECT period_id::text FROM operations.prokers WHERE id=$1::uuid`,scope.ProjectID).Scan(&periodID)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err=lockWritablePeriod(r.Context(),tx,periodID); err!=nil { writeWritablePeriodLockError(w,err); return }
	var lockedPeriodID,workflowStatus string
	err=tx.QueryRowContext(r.Context(),`SELECT period_id::text,workflow_status FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,scope.ProjectID).Scan(&lockedPeriodID,&workflowStatus)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if lockedPeriodID!=periodID { writeOperationsError(w,http.StatusConflict); return }
	if workflowStatus!="approved" { writeOperationsError(w,http.StatusConflict); return }
	if request.AssigneeMembershipID!=nil {
		var active bool
		err=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM organization.memberships WHERE id=$1::uuid AND period_id=$2::uuid AND status='active')`,strings.TrimSpace(*request.AssigneeMembershipID),periodID).Scan(&active)
		if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
		if !active { writeOperationsError(w,http.StatusBadRequest); return }
	}
	var item taskResponse
	var assignee sql.NullString
	var due string
	err=tx.QueryRowContext(r.Context(),`
		INSERT INTO operations.tasks(proker_id,period_id,title,description,assignee_membership_id,created_by,priority,due_at)
		VALUES($1::uuid,$2::uuid,$3,$4,$5::uuid,$6::uuid,$7,$8::timestamptz)
		RETURNING id::text,proker_id::text,period_id::text,title,description,assignee_membership_id::text,priority,status,progress_percent,
		COALESCE(to_char(due_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),''),
		to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`,scope.ProjectID,periodID,request.Title,request.Description,nullableString(request.AssigneeMembershipID),event.ActorUserID,request.Priority,dueAt).Scan(
		&item.ID,&item.ProkerID,&item.PeriodID,&item.Title,&item.Description,&assignee,&item.Priority,&item.Status,&item.ProgressPercent,&due,&item.UpdatedAt)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if assignee.Valid { item.AssigneeMembershipID=&assignee.String }
	if due!="" { item.DueAt=&due }
	after,_:=json.Marshal(item)
	if _,err=tx.ExecContext(r.Context(),`INSERT INTO operations.task_events(task_id,actor_user_id,event_type,note,after_state) VALUES($1::uuid,$2::uuid,'created','',$3::jsonb)`,item.ID,event.ActorUserID,string(after)); err!=nil {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	event.EntityType="task"; event.EntityID=item.ID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusCreated,item)
}

func (h *Handler) updateProkerTask(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	taskID:=strings.TrimSpace(r.PathValue("taskID"))
	if !ok || scope.Type!=authz.ScopeProject || !validOperationsUUID(scope.ProjectID) || !validOperationsUUID(taskID) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	var request taskRequest
	if !decodeTaskRequest(w,r,&request) { return }
	request.Title=strings.TrimSpace(request.Title)
	request.Description=strings.TrimSpace(request.Description)
	request.Priority=strings.TrimSpace(request.Priority)
	request.Status=strings.TrimSpace(request.Status)
	if request.Title=="" || len(request.Title)>180 || len(request.Description)>10000 ||
		(request.Priority!="low" && request.Priority!="normal" && request.Priority!="high" && request.Priority!="urgent") ||
		(request.Status!="todo" && request.Status!="in_progress" && request.Status!="blocked" && request.Status!="done" && request.Status!="cancelled") ||
		request.ProgressPercent<0 || request.ProgressPercent>100 || strings.TrimSpace(request.ExpectedUpdatedAt)=="" ||
		(request.AssigneeMembershipID!=nil && !validOperationsUUID(strings.TrimSpace(*request.AssigneeMembershipID))) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	if request.Status=="done" && request.ProgressPercent!=100 { writeOperationsError(w,http.StatusBadRequest); return }
	if request.Status!="done" && request.ProgressPercent==100 { writeOperationsError(w,http.StatusBadRequest); return }
	if _,err:=time.Parse(time.RFC3339Nano,request.ExpectedUpdatedAt); err!=nil { writeOperationsError(w,http.StatusBadRequest); return }
	dueAt,err:=parseOptionalTimestamp(request.DueAt)
	if err!=nil { writeOperationsError(w,http.StatusBadRequest); return }
	event:=auditlog.EventFromContext(r.Context(),"operations.task.updated",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable})
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	var periodID string
	err=tx.QueryRowContext(r.Context(),`SELECT period_id::text FROM operations.prokers WHERE id=$1::uuid AND workflow_status='approved'`,scope.ProjectID).Scan(&periodID)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusConflict); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err=lockWritablePeriod(r.Context(),tx,periodID); err!=nil { writeWritablePeriodLockError(w,err); return }
	var lockedPeriodID string
	err=tx.QueryRowContext(r.Context(),`SELECT period_id::text FROM operations.prokers WHERE id=$1::uuid AND workflow_status='approved' FOR UPDATE`,scope.ProjectID).Scan(&lockedPeriodID)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusConflict); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if lockedPeriodID!=periodID { writeOperationsError(w,http.StatusConflict); return }
	if request.AssigneeMembershipID!=nil {
		var active bool
		err=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM organization.memberships WHERE id=$1::uuid AND period_id=$2::uuid AND status='active')`,strings.TrimSpace(*request.AssigneeMembershipID),periodID).Scan(&active)
		if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
		if !active { writeOperationsError(w,http.StatusBadRequest); return }
	}
	var before taskResponse
	var assignee,due,completed sql.NullString
	err=tx.QueryRowContext(r.Context(),`
		SELECT id::text,proker_id::text,period_id::text,title,description,assignee_membership_id::text,priority,status,progress_percent,
		to_char(due_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		to_char(completed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.tasks WHERE id=$1::uuid AND proker_id=$2::uuid FOR UPDATE
	`,taskID,scope.ProjectID).Scan(&before.ID,&before.ProkerID,&before.PeriodID,&before.Title,&before.Description,&assignee,&before.Priority,&before.Status,&before.ProgressPercent,&due,&completed,&before.UpdatedAt)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if assignee.Valid { before.AssigneeMembershipID=&assignee.String }; if due.Valid { before.DueAt=&due.String }; if completed.Valid { before.CompletedAt=&completed.String }
	var item taskResponse
	var newAssignee sql.NullString
	var newDue,newCompleted string
	err=tx.QueryRowContext(r.Context(),`
		UPDATE operations.tasks SET title=$3,description=$4,assignee_membership_id=$5::uuid,priority=$6,status=$7,
		progress_percent=$8,due_at=$9::timestamptz,
		completed_at=CASE WHEN $7='done' THEN COALESCE(completed_at,CURRENT_TIMESTAMP) ELSE NULL END,
		updated_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid AND proker_id=$2::uuid AND updated_at=$10::timestamptz
		RETURNING id::text,proker_id::text,period_id::text,title,description,assignee_membership_id::text,priority,status,progress_percent,
		COALESCE(to_char(due_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),''),
		COALESCE(to_char(completed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),''),
		to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`,taskID,scope.ProjectID,request.Title,request.Description,nullableString(request.AssigneeMembershipID),request.Priority,request.Status,request.ProgressPercent,dueAt,request.ExpectedUpdatedAt).Scan(
		&item.ID,&item.ProkerID,&item.PeriodID,&item.Title,&item.Description,&newAssignee,&item.Priority,&item.Status,&item.ProgressPercent,&newDue,&newCompleted,&item.UpdatedAt)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusConflict); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if newAssignee.Valid { item.AssigneeMembershipID=&newAssignee.String }; if newDue!="" { item.DueAt=&newDue }; if newCompleted!="" { item.CompletedAt=&newCompleted }
	beforeJSON,_:=json.Marshal(before); afterJSON,_:=json.Marshal(item)
	note:=""
	if before.Status!=item.Status { note="status: "+before.Status+" -> "+item.Status }
	if _,err=tx.ExecContext(r.Context(),`INSERT INTO operations.task_events(task_id,actor_user_id,event_type,note,before_state,after_state) VALUES($1::uuid,$2::uuid,'updated',$3,$4::jsonb,$5::jsonb)`,taskID,event.ActorUserID,note,string(beforeJSON),string(afterJSON)); err!=nil {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	event.EntityType="task"; event.EntityID=taskID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusOK,item)
}

func (h *Handler) getProkerTaskHistory(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	taskID:=strings.TrimSpace(r.PathValue("taskID"))
	if !ok || scope.Type!=authz.ScopeProject || !validOperationsUUID(scope.ProjectID) || !validOperationsUUID(taskID) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	rows,err:=h.db.QueryContext(r.Context(),`
		SELECT e.id::text,e.event_type,e.note,e.actor_user_id::text,e.before_state,e.after_state,
		to_char(e.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.task_events e JOIN operations.tasks t ON t.id=e.task_id
		WHERE e.task_id=$1::uuid AND t.proker_id=$2::uuid ORDER BY e.created_at,e.id
	`,taskID,scope.ProjectID)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer rows.Close()
	type historyItem struct {
		ID string `json:"id"`; EventType string `json:"event_type"`; Note string `json:"note"`; ActorUserID string `json:"actor_user_id"`
		BeforeState json.RawMessage `json:"before_state,omitempty"`; AfterState json.RawMessage `json:"after_state"`; CreatedAt string `json:"created_at"`
	}
	items:=make([]historyItem,0)
	for rows.Next() { var item historyItem; var before []byte; var after []byte
		if err:=rows.Scan(&item.ID,&item.EventType,&item.Note,&item.ActorUserID,&before,&after,&item.CreatedAt); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
		if len(before)>0 { item.BeforeState=append(json.RawMessage(nil),before...) }; item.AfterState=append(json.RawMessage(nil),after...); items=append(items,item)
	}
	if err:=rows.Err(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items})
}

func decodeTaskRequest(w http.ResponseWriter,r *http.Request,dst *taskRequest) bool {
	r.Body=http.MaxBytesReader(w,r.Body,64*1024)
	decoder:=json.NewDecoder(r.Body); decoder.DisallowUnknownFields()
	if err:=decoder.Decode(dst); err!=nil { writeOperationsError(w,http.StatusBadRequest); return false }
	if err:=decoder.Decode(&struct{}{}); !errors.Is(err,io.EOF) { writeOperationsError(w,http.StatusBadRequest); return false }
	return true
}

func parseOptionalTimestamp(value *string) (any,error) {
	if value==nil || strings.TrimSpace(*value)=="" { return nil,nil }
	parsed,err:=time.Parse(time.RFC3339Nano,strings.TrimSpace(*value))
	if err!=nil { return nil,err }
	return parsed,nil
}
