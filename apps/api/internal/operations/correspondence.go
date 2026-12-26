package operations

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type correspondenceRequest struct {
	Direction string `json:"direction"`
	ReferenceNumber *string `json:"reference_number"`
	Subject string `json:"subject"`
	CounterpartyName string `json:"counterparty_name"`
	CorrespondenceDate *string `json:"correspondence_date"`
	ReceivedAt *string `json:"received_at"`
	SentAt *string `json:"sent_at"`
	Notes string `json:"notes"`
}

type correspondenceRecord struct {
	ID string `json:"id"`
	PeriodID string `json:"period_id"`
	Direction string `json:"direction"`
	ReferenceNumber *string `json:"reference_number"`
	Subject string `json:"subject"`
	CounterpartyName string `json:"counterparty_name"`
	CorrespondenceDate *string `json:"correspondence_date"`
	ReceivedAt *string `json:"received_at"`
	SentAt *string `json:"sent_at"`
	Status string `json:"status"`
	Notes string `json:"notes"`
	CreatedAt string `json:"created_at"`
}

func (h *Handler) correspondencePeriodScope(r *http.Request) (authz.Scope, error) {
	periodID := strings.TrimSpace(r.PathValue("periodID"))
	if !validOperationsUUID(periodID) {
		return authz.Scope{}, errors.New("invalid period id")
	}
	return authz.Scope{Type: authz.ScopePeriod, PeriodID: periodID}, nil
}

func (h *Handler) listCorrespondence(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	limit,offset,valid:=correspondenceListPagination(r)
	if !valid { writeOperationsError(w,http.StatusBadRequest); return }
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text,period_id::text,direction,reference_number,subject,counterparty_name,
		       correspondence_date::text,received_at::text,sent_at::text,status,notes,
		       to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.correspondence_records
		WHERE period_id=$1::uuid
		ORDER BY correspondence_date DESC NULLS LAST,created_at DESC,id
		LIMIT $2 OFFSET $3
	`, scope.PeriodID,limit+1,offset)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	records := make([]correspondenceRecord, 0, limit+1)
	for rows.Next() {
		var item correspondenceRecord
		var reference, correspondenceDate, receivedAt, sentAt sql.NullString
		if err := rows.Scan(&item.ID,&item.PeriodID,&item.Direction,&reference,&item.Subject,
			&item.CounterpartyName,&correspondenceDate,&receivedAt,&sentAt,&item.Status,&item.Notes,&item.CreatedAt); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		if reference.Valid { item.ReferenceNumber=&reference.String }
		if correspondenceDate.Valid { item.CorrespondenceDate=&correspondenceDate.String }
		if receivedAt.Valid { item.ReceivedAt=&receivedAt.String }
		if sentAt.Valid { item.SentAt=&sentAt.String }
		records=append(records,item)
	}
	if err := rows.Err(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	hasMore:=len(records)>limit
	if hasMore { records=records[:limit] }
	w.Header().Set("Cache-Control","no-store")
	writeOperationsJSON(w,http.StatusOK,map[string]any{"items":records,"limit":limit,"offset":offset,"has_more":hasMore})
}

func correspondenceListPagination(r *http.Request) (limit,offset int,ok bool) {
	limit,offset=100,0
	query:=r.URL.Query()
	if len(query["limit"])>1||len(query["offset"])>1{return 0,0,false}
	if raw:=query.Get("limit"); raw!="" { parsed,err:=strconv.Atoi(raw); if err!=nil||parsed<1||parsed>100 { return 0,0,false }; limit=parsed }
	if raw:=query.Get("offset"); raw!="" { parsed,err:=strconv.Atoi(raw); if err!=nil||parsed<0||parsed>10000 { return 0,0,false }; offset=parsed }
	return limit,offset,true
}

func (h *Handler) createCorrespondence(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if !validateOperationsJSONBody(w, r, 16*1024) { return }
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request correspondenceRequest
	if err := decoder.Decode(&request); err != nil {
		writeOperationsError(w,http.StatusBadRequest)
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeOperationsError(w,http.StatusBadRequest)
		return
	}
	request.Direction=strings.TrimSpace(request.Direction)
	request.Subject=strings.TrimSpace(request.Subject)
	request.CounterpartyName=strings.TrimSpace(request.CounterpartyName)
	request.Notes=strings.TrimSpace(request.Notes)
	if request.ReferenceNumber != nil {
		value:=strings.TrimSpace(*request.ReferenceNumber)
		if value=="" { request.ReferenceNumber=nil } else if len(value)>100 { writeOperationsError(w,http.StatusBadRequest); return } else { request.ReferenceNumber=&value }
	}
	if (request.Direction!="incoming" && request.Direction!="outgoing") || request.Subject=="" || len(request.Subject)>240 || len(request.CounterpartyName)>180 || len(request.Notes)>8000 {
		writeOperationsError(w,http.StatusBadRequest)
		return
	}
	correspondenceDate,err:=parseOptionalDate(request.CorrespondenceDate)
	if err!=nil { writeOperationsError(w,http.StatusBadRequest); return }
	receivedAt,err:=parseOptionalDate(request.ReceivedAt)
	if err!=nil { writeOperationsError(w,http.StatusBadRequest); return }
	sentAt,err:=parseOptionalDate(request.SentAt)
	if err!=nil || (request.Direction=="incoming" && sentAt!=nil) || (request.Direction=="outgoing" && receivedAt!=nil) {
		writeOperationsError(w,http.StatusBadRequest)
		return
	}
	event:=auditlog.EventFromContext(r.Context(),"secretariat.correspondence.created",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) {
		writeOperationsError(w,http.StatusUnauthorized)
		return
	}
	after:=map[string]any{
		"period_id":scope.PeriodID,"direction":request.Direction,"reference_number":request.ReferenceNumber,
		"subject":request.Subject,"counterparty_name":request.CounterpartyName,
		"correspondence_date":request.CorrespondenceDate,"received_at":request.ReceivedAt,"sent_at":request.SentAt,
		"status":"registered","notes":request.Notes,
	}
	snapshot,err:=json.Marshal(after)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable})
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	if err:=lockWritablePeriod(r.Context(),tx,scope.PeriodID); err!=nil { writeWritablePeriodLockError(w,err); return }
	var id string
	err=tx.QueryRowContext(r.Context(),`
		INSERT INTO operations.correspondence_records
		  (period_id,direction,reference_number,subject,counterparty_name,correspondence_date,received_at,sent_at,notes,created_by)
		VALUES ($1::uuid,$2,$3,$4,$5,$6::date,$7::date,$8::date,$9,$10::uuid)
		RETURNING id::text
	`,scope.PeriodID,request.Direction,nullableString(request.ReferenceNumber),request.Subject,
		request.CounterpartyName,nullableDate(correspondenceDate),nullableDate(receivedAt),nullableDate(sentAt),request.Notes,event.ActorUserID).Scan(&id)
	if err != nil {
		var pgErr interface{ SQLState() string }
		if errors.As(err,&pgErr) && pgErr.SQLState()=="23505" { writeOperationsError(w,http.StatusConflict); return }
		writeOperationsError(w,http.StatusServiceUnavailable)
		return
	}
	if _,err=tx.ExecContext(r.Context(),`
		INSERT INTO operations.correspondence_events(correspondence_id,actor_user_id,event_type,after_state)
		VALUES ($1::uuid,$2::uuid,'created',$3::jsonb)
	`,id,event.ActorUserID,string(snapshot)); err!=nil {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	event.EntityType="correspondence"
	event.EntityID=id
	if err:=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	if err:=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusCreated,map[string]string{"id":id,"status":"registered"})
}


func (h *Handler) listCorrespondenceHistory(w http.ResponseWriter,r *http.Request) {
	w.Header().Set("Cache-Control","no-store")
	scope,ok:=authz.ScopeFromContext(r.Context())
	recordID:=strings.TrimSpace(r.PathValue("correspondenceID"))
	if !ok || scope.Type!=authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) || !validOperationsUUID(recordID) {
		writeOperationsError(w,http.StatusBadRequest)
		return
	}
	limit,offset,valid:=correspondenceListPagination(r)
	if !valid { writeOperationsError(w,http.StatusBadRequest); return }
	rows,err:=h.db.QueryContext(r.Context(),`
		SELECT e.id::text,e.event_type,e.before_state,e.after_state,e.reason,
		       e.actor_user_id::text,
		       to_char(e.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.correspondence_events e
		INNER JOIN operations.correspondence_records c ON c.id=e.correspondence_id
		WHERE c.id=$1::uuid AND c.period_id=$2::uuid
		ORDER BY e.created_at DESC,e.id DESC
		LIMIT $3 OFFSET $4
	`,recordID,scope.PeriodID,limit+1,offset)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer rows.Close()
	items:=make([]map[string]any,0,limit+1)
	for rows.Next() {
		var id,eventType,actorID,createdAt,reason string
		var beforeState,afterState []byte
		if err:=rows.Scan(&id,&eventType,&beforeState,&afterState,&reason,&actorID,&createdAt); err!=nil {
			writeOperationsError(w,http.StatusServiceUnavailable)
			return
		}
		item:=map[string]any{"id":id,"event_type":eventType,"reason":reason,"actor_user_id":actorID,"created_at":createdAt}
		if len(beforeState)>0 {
			var value any
			if err:=json.Unmarshal(beforeState,&value); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
			item["before_state"]=value
		}
		var after any
		if err:=json.Unmarshal(afterState,&after); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
		item["after_state"]=after
		items=append(items,item)
	}
	if err:=rows.Err(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	hasMore:=len(items)>limit
	if hasMore { items=items[:limit] }
	writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items,"limit":limit,"offset":offset,"has_more":hasMore})
}
