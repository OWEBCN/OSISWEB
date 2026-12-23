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

type checklistItem struct {
	ID string `json:"id"`
	ProkerID string `json:"proker_id"`
	PeriodID string `json:"period_id"`
	ItemKey string `json:"item_key"`
	Title string `json:"title"`
	Description string `json:"description"`
	Required bool `json:"is_required"`
	Status string `json:"status"`
	OwnerMembershipID *string `json:"owner_membership_id"`
	DueOn *string `json:"due_on"`
	UpdatedAt string `json:"updated_at"`
}

type checklistItemRequest struct {
	ItemKey string `json:"item_key"`
	Title string `json:"title"`
	Description string `json:"description"`
	Required bool `json:"is_required"`
	Status string `json:"status"`
	OwnerMembershipID *string `json:"owner_membership_id"`
	DueOn *string `json:"due_on"`
	ExpectedUpdatedAt string `json:"expected_updated_at,omitempty"`
}

func (h *Handler) listProkerChecklist(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text,proker_id::text,period_id::text,item_key,title,description,is_required,status,
		       owner_membership_id::text,due_on::text,
		       to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.proker_checklist_items
		WHERE proker_id=$1::uuid
		ORDER BY is_required DESC,due_on NULLS LAST,created_at,id
	`, scope.ProjectID)
	if err != nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer rows.Close()
	items := make([]checklistItem,0)
	for rows.Next() {
		var item checklistItem
		var owner,due sql.NullString
		if err:=rows.Scan(&item.ID,&item.ProkerID,&item.PeriodID,&item.ItemKey,&item.Title,&item.Description,
			&item.Required,&item.Status,&owner,&due,&item.UpdatedAt); err!=nil {
			writeOperationsError(w,http.StatusServiceUnavailable); return
		}
		if owner.Valid { item.OwnerMembershipID=&owner.String }
		if due.Valid { item.DueOn=&due.String }
		items=append(items,item)
	}
	if err:=rows.Err(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	requiredTotal:=0
	requiredAccepted:=0
	for _,item:=range items {
		if item.Required {
			requiredTotal++
			if item.Status=="accepted" { requiredAccepted++ }
		}
	}
	writeOperationsJSON(w,http.StatusOK,map[string]any{
		"items":items,
		"summary":map[string]any{
			"required_total":requiredTotal,
			"required_accepted":requiredAccepted,
			"required_complete":requiredTotal>0 && requiredAccepted==requiredTotal,
		},
	})
}

func (h *Handler) createProkerChecklistItem(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	if !ok || scope.Type!=authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	request,valid:=decodeChecklistRequest(w,r)
	if !valid { return }
	request.ItemKey=strings.TrimSpace(request.ItemKey)
	request.Title=strings.TrimSpace(request.Title)
	request.Description=strings.TrimSpace(request.Description)
	if request.ItemKey=="" || len(request.ItemKey)>64 || request.Title=="" || len(request.Title)>180 || len(request.Description)>10000 {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	if request.Status=="" { request.Status="not_started" }
	if !validChecklistStatus(request.Status) || request.Status!="not_started" {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	if request.OwnerMembershipID!=nil {
		value:=strings.TrimSpace(*request.OwnerMembershipID)
		if !validOperationsUUID(value) { writeOperationsError(w,http.StatusBadRequest); return }
		request.OwnerMembershipID=&value
	}
	due,err:=parseOptionalDate(request.DueOn)
	if err!=nil { writeOperationsError(w,http.StatusBadRequest); return }
	event:=auditlog.EventFromContext(r.Context(),"operations.proker_checklist.created",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable})
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	var periodID string
	err=tx.QueryRowContext(r.Context(),`SELECT period_id::text FROM operations.prokers WHERE id=$1::uuid`,scope.ProjectID).Scan(&periodID)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err = lockChecklistPeriod(r.Context(), tx, periodID); err != nil {
		writeChecklistPeriodLockError(w, err)
		return
	}
	var lockedPeriodID string
	err=tx.QueryRowContext(r.Context(),`SELECT period_id::text FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,scope.ProjectID).Scan(&lockedPeriodID)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if lockedPeriodID != periodID { writeOperationsError(w,http.StatusConflict); return }
	if request.OwnerMembershipID!=nil {
		var active bool
		err=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM organization.memberships WHERE id=$1::uuid AND period_id=$2::uuid AND status='active')`,*request.OwnerMembershipID,periodID).Scan(&active)
		if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
		if !active { writeOperationsError(w,http.StatusBadRequest); return }
	}
	item,err:=insertChecklistItem(r,tx,scope.ProjectID,periodID,event.ActorUserID,request,due)
	if err!=nil {
		if strings.Contains(strings.ToLower(err.Error()),"unique") { writeOperationsError(w,http.StatusConflict) } else { writeOperationsError(w,http.StatusServiceUnavailable) }
		return
	}
	after,_:=json.Marshal(item)
	if _,err=tx.ExecContext(r.Context(),`INSERT INTO operations.proker_checklist_events(checklist_item_id,actor_user_id,event_type,after_state) VALUES($1::uuid,$2::uuid,'created',$3::jsonb)`,item.ID,event.ActorUserID,string(after)); err!=nil {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	event.EntityType="proker_checklist_item"; event.EntityID=item.ID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusCreated,item)
}

func insertChecklistItem(r *http.Request,tx *sql.Tx,prokerID,periodID,actorID string,request checklistItemRequest,due *time.Time)(checklistItem,error) {
	var item checklistItem
	var owner,dueOn sql.NullString
	err:=tx.QueryRowContext(r.Context(),`
		INSERT INTO operations.proker_checklist_items(proker_id,period_id,item_key,title,description,is_required,status,owner_membership_id,due_on,created_by)
		VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,'not_started',$7::uuid,$8::date,$9::uuid)
		RETURNING id::text,proker_id::text,period_id::text,item_key,title,description,is_required,status,owner_membership_id::text,due_on::text,
		          to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`,prokerID,periodID,request.ItemKey,request.Title,request.Description,request.Required,nullableString(request.OwnerMembershipID),nullableDate(due),actorID).
		Scan(&item.ID,&item.ProkerID,&item.PeriodID,&item.ItemKey,&item.Title,&item.Description,&item.Required,&item.Status,&owner,&dueOn,&item.UpdatedAt)
	if owner.Valid { item.OwnerMembershipID=&owner.String }
	if dueOn.Valid { item.DueOn=&dueOn.String }
	return item,err
}

func (h *Handler) updateProkerChecklistItem(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	itemID:=strings.TrimSpace(r.PathValue("itemID"))
	if !ok || scope.Type!=authz.ScopeProject || !validOperationsUUID(scope.ProjectID) || !validOperationsUUID(itemID) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	request,valid:=decodeChecklistRequest(w,r)
	if !valid { return }
	request.Title=strings.TrimSpace(request.Title)
	request.Description=strings.TrimSpace(request.Description)
	request.Status=strings.TrimSpace(request.Status)
	if request.Title=="" || len(request.Title)>180 || len(request.Description)>10000 || !validChecklistStatus(request.Status) ||
		strings.TrimSpace(request.ExpectedUpdatedAt)=="" || (request.OwnerMembershipID!=nil && !validOperationsUUID(strings.TrimSpace(*request.OwnerMembershipID))) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	expected,err:=time.Parse(time.RFC3339Nano,request.ExpectedUpdatedAt)
	if err!=nil { writeOperationsError(w,http.StatusBadRequest); return }
	due,err:=parseOptionalDate(request.DueOn)
	if err!=nil { writeOperationsError(w,http.StatusBadRequest); return }
	event:=auditlog.EventFromContext(r.Context(),"operations.proker_checklist.updated",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable})
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer tx.Rollback()

	var periodID string
	err=tx.QueryRowContext(r.Context(), `SELECT period_id::text FROM operations.prokers WHERE id=$1::uuid`, scope.ProjectID).Scan(&periodID)
	if errors.Is(err, sql.ErrNoRows) { writeOperationsError(w, http.StatusNotFound); return }
	if err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	if err = lockChecklistPeriod(r.Context(), tx, periodID); err != nil {
		writeChecklistPeriodLockError(w, err)
		return
	}
	var lockedPeriodID string
	err=tx.QueryRowContext(r.Context(), `SELECT period_id::text FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`, scope.ProjectID).Scan(&lockedPeriodID)
	if errors.Is(err, sql.ErrNoRows) { writeOperationsError(w, http.StatusNotFound); return }
	if err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	if lockedPeriodID != periodID { writeOperationsError(w, http.StatusConflict); return }
	var before checklistItem
	var owner,dueOn sql.NullString
	err=tx.QueryRowContext(r.Context(),`
		SELECT id::text,proker_id::text,period_id::text,item_key,title,description,is_required,status,owner_membership_id::text,due_on::text,
		       to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.proker_checklist_items WHERE id=$1::uuid AND proker_id=$2::uuid AND period_id=$3::uuid FOR UPDATE
	`,itemID,scope.ProjectID,periodID).Scan(&before.ID,&before.ProkerID,&before.PeriodID,&before.ItemKey,&before.Title,&before.Description,&before.Required,&before.Status,&owner,&dueOn,&before.UpdatedAt)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if owner.Valid { before.OwnerMembershipID=&owner.String }; if dueOn.Valid { before.DueOn=&dueOn.String }
	if before.Status=="accepted" || !validChecklistTransition(before.Status,request.Status) {
		writeOperationsError(w,http.StatusConflict); return
	}
	if request.OwnerMembershipID!=nil {
		value:=strings.TrimSpace(*request.OwnerMembershipID)
		var active bool
		err=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM organization.memberships WHERE id=$1::uuid AND period_id=$2::uuid AND status='active')`,value,before.PeriodID).Scan(&active)
		if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
		if !active { writeOperationsError(w,http.StatusBadRequest); return }
		request.OwnerMembershipID=&value
	}
	var item checklistItem
	var newOwner,newDue sql.NullString
	err=tx.QueryRowContext(r.Context(),`
		UPDATE operations.proker_checklist_items
		SET title=$3,description=$4,status=$5,owner_membership_id=$6::uuid,due_on=$7::date,updated_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid AND proker_id=$2::uuid AND updated_at=$8::timestamptz
		RETURNING id::text,proker_id::text,period_id::text,item_key,title,description,is_required,status,owner_membership_id::text,due_on::text,
		          to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`,itemID,scope.ProjectID,request.Title,request.Description,request.Status,nullableString(request.OwnerMembershipID),nullableDate(due),expected).
		Scan(&item.ID,&item.ProkerID,&item.PeriodID,&item.ItemKey,&item.Title,&item.Description,&item.Required,&item.Status,&newOwner,&newDue,&item.UpdatedAt)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusConflict); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if newOwner.Valid { item.OwnerMembershipID=&newOwner.String }; if newDue.Valid { item.DueOn=&newDue.String }
	beforeJSON,_:=json.Marshal(before); afterJSON,_:=json.Marshal(item)
	if _,err=tx.ExecContext(r.Context(),`INSERT INTO operations.proker_checklist_events(checklist_item_id,actor_user_id,event_type,before_state,after_state) VALUES($1::uuid,$2::uuid,'updated',$3::jsonb,$4::jsonb)`,item.ID,event.ActorUserID,string(beforeJSON),string(afterJSON)); err!=nil {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	event.EntityType="proker_checklist_item"; event.EntityID=item.ID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusOK,item)
}

func decodeChecklistRequest(w http.ResponseWriter,r *http.Request)(checklistItemRequest,bool) {
	r.Body=http.MaxBytesReader(w,r.Body,64*1024)
	decoder:=json.NewDecoder(r.Body); decoder.DisallowUnknownFields()
	var request checklistItemRequest
	if err:=decoder.Decode(&request); err!=nil { writeOperationsError(w,http.StatusBadRequest); return request,false }
	if err:=decoder.Decode(&struct{}{}); !errors.Is(err,io.EOF) { writeOperationsError(w,http.StatusBadRequest); return request,false }
	return request,true
}

func validChecklistStatus(status string) bool {
	switch status { case "not_started","in_progress","submitted","accepted","needs_revision": return true }
	return false
}

func validChecklistTransition(from,to string) bool {
	switch from {
	case "not_started": return to=="in_progress" || to=="submitted"
	case "in_progress": return to=="submitted"
	case "submitted": return to=="accepted" || to=="needs_revision"
	case "needs_revision": return to=="in_progress" || to=="submitted"
	}
	return false
}

var _ = errors.Is


type checklistEvent struct {
	ID string `json:"id"`
	ActorUserID string `json:"actor_user_id"`
	EventType string `json:"event_type"`
	Reason string `json:"reason"`
	BeforeState json.RawMessage `json:"before_state,omitempty"`
	AfterState json.RawMessage `json:"after_state"`
	CreatedAt string `json:"created_at"`
}

func (h *Handler) getProkerChecklistHistory(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	itemID:=strings.TrimSpace(r.PathValue("itemID"))
	if !ok || scope.Type!=authz.ScopeProject || !validOperationsUUID(scope.ProjectID) || !validOperationsUUID(itemID) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	rows,err:=h.db.QueryContext(r.Context(),`
		SELECT event.id::text,event.actor_user_id::text,event.event_type,event.reason,
		       event.before_state,event.after_state,
		       to_char(event.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.proker_checklist_events event
		INNER JOIN operations.proker_checklist_items item ON item.id=event.checklist_item_id
		WHERE item.id=$1::uuid AND item.proker_id=$2::uuid
		ORDER BY event.created_at,event.id
	`,itemID,scope.ProjectID)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer rows.Close()
	items:=make([]checklistEvent,0)
	for rows.Next() {
		var item checklistEvent
		var before []byte
		var after []byte
		if err:=rows.Scan(&item.ID,&item.ActorUserID,&item.EventType,&item.Reason,&before,&after,&item.CreatedAt); err!=nil {
			writeOperationsError(w,http.StatusServiceUnavailable); return
		}
		if len(before)>0 { item.BeforeState=json.RawMessage(append([]byte(nil),before...)) }
		item.AfterState=json.RawMessage(append([]byte(nil),after...))
		items=append(items,item)
	}
	if err:=rows.Err(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items})
}
