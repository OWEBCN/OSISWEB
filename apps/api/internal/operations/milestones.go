package operations

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type milestoneRequest struct {
	Title string `json:"title"`
	Description string `json:"description"`
	StartsOn *string `json:"starts_on"`
	DueOn *string `json:"due_on"`
	Status string `json:"status,omitempty"`
	ExpectedUpdatedAt string `json:"expected_updated_at,omitempty"`
	SortOrder *int `json:"sort_order,omitempty"`
}
func validMilestoneDateRange(starts, due *time.Time) bool {
	return starts == nil || due == nil || !due.Before(*starts)
}

func validMilestoneSortOrder(value *int) bool {
	return value == nil || (*value >= 0 && *value <= 1000000)
}

type milestoneResponse struct {
	ID string `json:"id"`
	ProkerID string `json:"proker_id"`
	Title string `json:"title"`
	Description string `json:"description"`
	StartsOn *string `json:"starts_on"`
	DueOn *string `json:"due_on"`
	Status string `json:"status"`
	SortOrder int `json:"sort_order"`
	CompletedAt *string `json:"completed_at"`
	UpdatedAt string `json:"updated_at"`
	DependsOn []string `json:"depends_on"`
}

func scanMilestone(row interface{ Scan(...any) error }) (milestoneResponse,error) {
	var item milestoneResponse; var starts,due,completed sql.NullString
	err:=row.Scan(&item.ID,&item.ProkerID,&item.Title,&item.Description,&starts,&due,&item.Status,&item.SortOrder,&completed,&item.UpdatedAt)
	if starts.Valid { item.StartsOn=&starts.String }; if due.Valid { item.DueOn=&due.String }; if completed.Valid { item.CompletedAt=&completed.String }; item.DependsOn=make([]string,0)
	return item,err
}
const milestoneSelect = `SELECT id::text,proker_id::text,title,description,
to_char(starts_on,'YYYY-MM-DD'),to_char(due_on,'YYYY-MM-DD'),status,sort_order,
to_char(completed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
FROM operations.proker_milestones`

func (h *Handler) listProkerMilestones(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context()); if !ok||scope.Type!=authz.ScopeProject||!validOperationsUUID(scope.ProjectID){writeOperationsError(w,http.StatusServiceUnavailable);return}
	rows,err:=h.db.QueryContext(r.Context(),milestoneSelect+` WHERE proker_id=$1::uuid ORDER BY sort_order,due_on NULLS LAST,id`,scope.ProjectID)
	if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}; defer rows.Close()
	items:=make([]milestoneResponse,0)
	for rows.Next(){item,e:=scanMilestone(rows);if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};items=append(items,item)}
	if err=rows.Err();err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	for i:=range items {
		deps,e:=h.db.QueryContext(r.Context(),`SELECT depends_on_milestone_id::text FROM operations.milestone_dependencies WHERE milestone_id=$1::uuid AND removed_at IS NULL ORDER BY depends_on_milestone_id`,items[i].ID)
		if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
		for deps.Next(){var id string;if e=deps.Scan(&id);e!=nil{deps.Close();writeOperationsError(w,http.StatusServiceUnavailable);return};items[i].DependsOn=append(items[i].DependsOn,id)}
		if e=deps.Err();e!=nil{deps.Close();writeOperationsError(w,http.StatusServiceUnavailable);return};deps.Close()
	}
	writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items})
}

func (h *Handler) createProkerMilestone(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context());if !ok||scope.Type!=authz.ScopeProject||!validOperationsUUID(scope.ProjectID){writeOperationsError(w,http.StatusBadRequest);return}
	var req milestoneRequest;if !decodeCommitteeJSON(w,r,&req){return}
	req.Title=strings.TrimSpace(req.Title);req.Description=strings.TrimSpace(req.Description)
	if req.Title==""||len(req.Title)>180||len(req.Description)>10000{writeOperationsError(w,http.StatusBadRequest);return}
	starts,err:=parseOptionalDate(req.StartsOn);if err!=nil{writeOperationsError(w,http.StatusBadRequest);return}; due,err:=parseOptionalDate(req.DueOn);if err!=nil||!validMilestoneDateRange(starts,due){writeOperationsError(w,http.StatusBadRequest);return}
	event:=auditlog.EventFromContext(r.Context(),"operations.milestone.created",auditlog.OutcomeSuccess);if event.ActorType!=auditlog.ActorUser||!validOperationsUUID(event.ActorUserID){writeOperationsError(w,http.StatusUnauthorized);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer tx.Rollback()
	var approved bool;err=tx.QueryRowContext(r.Context(),`SELECT workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,scope.ProjectID).Scan(&approved)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if !approved{writeOperationsError(w,http.StatusConflict);return}
	var item milestoneResponse
	row:=tx.QueryRowContext(r.Context(),`INSERT INTO operations.proker_milestones(proker_id,title,description,starts_on,due_on,created_by) VALUES($1::uuid,$2,$3,$4::date,$5::date,$6::uuid) RETURNING id::text,proker_id::text,title,description,to_char(starts_on,'YYYY-MM-DD'),to_char(due_on,'YYYY-MM-DD'),status,sort_order,NULL,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,scope.ProjectID,req.Title,req.Description,nullableDate(starts),nullableDate(due),event.ActorUserID)
	var startValue,dueValue sql.NullString;err=row.Scan(&item.ID,&item.ProkerID,&item.Title,&item.Description,&startValue,&dueValue,&item.Status,&item.SortOrder,&item.CompletedAt,&item.UpdatedAt)
	if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if startValue.Valid{item.StartsOn=&startValue.String};if dueValue.Valid{item.DueOn=&dueValue.String};item.DependsOn=make([]string,0)
	after,_:=json.Marshal(item);if _,err=tx.ExecContext(r.Context(),`INSERT INTO operations.milestone_events(milestone_id,actor_user_id,event_type,after_state) VALUES($1::uuid,$2::uuid,'created',$3::jsonb)`,item.ID,event.ActorUserID,string(after));err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	event.EntityType="milestone";event.EntityID=item.ID;if err=auditlog.NewWriter(tx).Write(r.Context(),event);err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	if err=tx.Commit();err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusCreated,item)
}

func (h *Handler) updateProkerMilestone(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context());id:=strings.TrimSpace(r.PathValue("milestoneID"))
	if !ok||scope.Type!=authz.ScopeProject||!validOperationsUUID(scope.ProjectID)||!validOperationsUUID(id){writeOperationsError(w,http.StatusBadRequest);return}
	var req milestoneRequest;if !decodeCommitteeJSON(w,r,&req){return}
	req.Title=strings.TrimSpace(req.Title);req.Description=strings.TrimSpace(req.Description);req.Status=strings.TrimSpace(req.Status)
	if req.Title==""||len(req.Title)>180||len(req.Description)>10000||(req.Status!="pending"&&req.Status!="in_progress"&&req.Status!="done"&&req.Status!="cancelled")||strings.TrimSpace(req.ExpectedUpdatedAt)==""||!validMilestoneSortOrder(req.SortOrder){writeOperationsError(w,http.StatusBadRequest);return}
	if _,err:=time.Parse(time.RFC3339Nano,req.ExpectedUpdatedAt);err!=nil{writeOperationsError(w,http.StatusBadRequest);return}
	starts,err:=parseOptionalDate(req.StartsOn);if err!=nil{writeOperationsError(w,http.StatusBadRequest);return}; due,err:=parseOptionalDate(req.DueOn);if err!=nil||!validMilestoneDateRange(starts,due){writeOperationsError(w,http.StatusBadRequest);return}
	event:=auditlog.EventFromContext(r.Context(),"operations.milestone.updated",auditlog.OutcomeSuccess);if event.ActorType!=auditlog.ActorUser||!validOperationsUUID(event.ActorUserID){writeOperationsError(w,http.StatusUnauthorized);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer tx.Rollback()
	var approved bool;err=tx.QueryRowContext(r.Context(),`SELECT workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,scope.ProjectID).Scan(&approved)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if !approved{writeOperationsError(w,http.StatusConflict);return}
	before,err:=scanMilestone(tx.QueryRowContext(r.Context(),milestoneSelect+` WHERE id=$1::uuid AND proker_id=$2::uuid FOR UPDATE`,id,scope.ProjectID))
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	if req.Status=="done" {var pending bool;err=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM operations.milestone_dependencies d JOIN operations.proker_milestones dep ON dep.id=d.depends_on_milestone_id WHERE d.milestone_id=$1::uuid AND d.removed_at IS NULL AND dep.status<>'done')`,id).Scan(&pending);if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if pending{writeOperationsError(w,http.StatusConflict);return}}
	item,err:=scanMilestone(tx.QueryRowContext(r.Context(),`UPDATE operations.proker_milestones SET title=$3,description=$4,starts_on=$5::date,due_on=$6::date,status=$7::varchar(16),sort_order=COALESCE($8::integer,sort_order),completed_at=CASE WHEN $7::varchar(16)='done' THEN COALESCE(completed_at,CURRENT_TIMESTAMP) ELSE NULL END,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND proker_id=$2::uuid AND updated_at=$9::timestamptz RETURNING id::text,proker_id::text,title,description,to_char(starts_on,'YYYY-MM-DD'),to_char(due_on,'YYYY-MM-DD'),status,sort_order,to_char(completed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,id,scope.ProjectID,req.Title,req.Description,nullableDate(starts),nullableDate(due),req.Status,req.SortOrder,req.ExpectedUpdatedAt))
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,http.StatusConflict);return};if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	deps,err:=tx.QueryContext(r.Context(),`SELECT depends_on_milestone_id::text FROM operations.milestone_dependencies WHERE milestone_id=$1::uuid AND removed_at IS NULL`,id);if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};for deps.Next(){var x string;if err=deps.Scan(&x);err!=nil{deps.Close();writeOperationsError(w,http.StatusServiceUnavailable);return};item.DependsOn=append(item.DependsOn,x)};deps.Close()
	b,_:=json.Marshal(before);a,_:=json.Marshal(item);if _,err=tx.ExecContext(r.Context(),`INSERT INTO operations.milestone_events(milestone_id,actor_user_id,event_type,before_state,after_state) VALUES($1::uuid,$2::uuid,'updated',$3::jsonb,$4::jsonb)`,id,event.ActorUserID,string(b),string(a));err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	event.EntityType="milestone";event.EntityID=id;if err=auditlog.NewWriter(tx).Write(r.Context(),event);err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if err=tx.Commit();err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusOK,item)
}

type milestoneReorderItem struct {
	ID string `json:"id"`
	ExpectedUpdatedAt string `json:"expected_updated_at"`
}
type milestoneReorderRequest struct {
	Items []milestoneReorderItem `json:"items"`
}

func validMilestoneReorderItems(items []milestoneReorderItem) bool {
	if len(items) == 0 || len(items) > 500 {
		return false
	}
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if !validOperationsUUID(item.ID) || strings.TrimSpace(item.ExpectedUpdatedAt) == "" {
			return false
		}
		if _, err := time.Parse(time.RFC3339Nano, item.ExpectedUpdatedAt); err != nil {
			return false
		}
		if _, exists := seen[item.ID]; exists {
			return false
		}
		seen[item.ID] = struct{}{}
	}
	return true
}

func (h *Handler) reorderProkerMilestones(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var req milestoneReorderRequest
	if !decodeCommitteeJSON(w, r, &req) {
		return
	}
	if !validMilestoneReorderItems(req.Items) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}

	event := auditlog.EventFromContext(r.Context(), "operations.milestones.reordered", auditlog.OutcomeSuccess)
	if event.ActorType != auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) {
		writeOperationsError(w, http.StatusUnauthorized)
		return
	}
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()

	var approved bool
	err = tx.QueryRowContext(r.Context(), `SELECT workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`, scope.ProjectID).Scan(&approved)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if !approved {
		writeOperationsError(w, http.StatusConflict)
		return
	}

	rows, err := tx.QueryContext(r.Context(), milestoneSelect+` WHERE proker_id=$1::uuid ORDER BY sort_order,due_on NULLS LAST,id FOR UPDATE`, scope.ProjectID)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	current := make(map[string]milestoneResponse, len(req.Items))
	for rows.Next() {
		item, scanErr := scanMilestone(rows)
		if scanErr != nil {
			rows.Close()
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		current[item.ID] = item
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	rows.Close()
	if len(current) != len(req.Items) {
		writeOperationsError(w, http.StatusConflict)
		return
	}
	for _, entry := range req.Items {
		before, exists := current[entry.ID]
		if !exists || before.UpdatedAt != entry.ExpectedUpdatedAt {
			writeOperationsError(w, http.StatusConflict)
			return
		}
	}

	updated := make([]milestoneResponse, 0, len(req.Items))
	for index, entry := range req.Items {
		before := current[entry.ID]
		if before.SortOrder == index {
			updated = append(updated, before)
			continue
		}
		after, updateErr := scanMilestone(tx.QueryRowContext(r.Context(), `
			UPDATE operations.proker_milestones
			SET sort_order=$3, updated_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid AND proker_id=$2::uuid AND updated_at=$4::timestamptz
			RETURNING id::text,proker_id::text,title,description,to_char(starts_on,'YYYY-MM-DD'),to_char(due_on,'YYYY-MM-DD'),status,sort_order,
				to_char(completed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
				to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,
			entry.ID, scope.ProjectID, index, entry.ExpectedUpdatedAt))
		if errors.Is(updateErr, sql.ErrNoRows) {
			writeOperationsError(w, http.StatusConflict)
			return
		}
		if updateErr != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		beforeJSON, _ := json.Marshal(before)
		afterJSON, _ := json.Marshal(after)
		if _, err = tx.ExecContext(r.Context(), `INSERT INTO operations.milestone_events(milestone_id,actor_user_id,event_type,before_state,after_state) VALUES($1::uuid,$2::uuid,'updated',$3::jsonb,$4::jsonb)`, entry.ID, event.ActorUserID, string(beforeJSON), string(afterJSON)); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		event.EntityType = "milestone"
		event.EntityID = entry.ID
		if err = auditlog.NewWriter(tx).Write(r.Context(), event); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		updated = append(updated, after)
	}
	if err = tx.Commit(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]any{"items": updated})
}

func (h *Handler) addMilestoneDependency(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context());id:=strings.TrimSpace(r.PathValue("milestoneID"));depends:=strings.TrimSpace(r.PathValue("dependsOnID"))
	if !ok||scope.Type!=authz.ScopeProject||!validOperationsUUID(scope.ProjectID)||!validOperationsUUID(id)||!validOperationsUUID(depends)||id==depends{writeOperationsError(w,http.StatusBadRequest);return}
	event:=auditlog.EventFromContext(r.Context(),"operations.milestone.dependency_added",auditlog.OutcomeSuccess);if event.ActorType!=auditlog.ActorUser||!validOperationsUUID(event.ActorUserID){writeOperationsError(w,http.StatusUnauthorized);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer tx.Rollback()
	var approved bool;err=tx.QueryRowContext(r.Context(),`SELECT workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,scope.ProjectID).Scan(&approved);if err!=nil{writeOperationsError(w,http.StatusNotFound);return};if !approved{writeOperationsError(w,http.StatusConflict);return}
	var both bool;err=tx.QueryRowContext(r.Context(),`SELECT (SELECT count(*)=2 FROM operations.proker_milestones WHERE proker_id=$1::uuid AND id IN ($2::uuid,$3::uuid))`,scope.ProjectID,id,depends).Scan(&both);if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if !both{writeOperationsError(w,http.StatusBadRequest);return}
	var cycle bool;err=tx.QueryRowContext(r.Context(),`WITH RECURSIVE chain(id) AS (SELECT depends_on_milestone_id FROM operations.milestone_dependencies WHERE milestone_id=$1::uuid AND removed_at IS NULL UNION SELECT d.depends_on_milestone_id FROM operations.milestone_dependencies d JOIN chain c ON d.milestone_id=c.id WHERE d.removed_at IS NULL) SELECT EXISTS(SELECT 1 FROM chain WHERE id=$2::uuid)`,depends,id).Scan(&cycle);if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if cycle{writeOperationsError(w,http.StatusConflict);return}
	_,err=tx.ExecContext(r.Context(),`INSERT INTO operations.milestone_dependencies(milestone_id,depends_on_milestone_id,created_by) VALUES($1::uuid,$2::uuid,$3::uuid)`,id,depends,event.ActorUserID);if err!=nil{writeOperationsError(w,http.StatusConflict);return}
	after,_:=json.Marshal(map[string]string{"milestone_id":id,"depends_on_milestone_id":depends})
	if _,err=tx.ExecContext(r.Context(),`INSERT INTO operations.milestone_events(milestone_id,actor_user_id,event_type,after_state) VALUES($1::uuid,$2::uuid,'dependency_added',$3::jsonb)`,id,event.ActorUserID,string(after));err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	event.EntityType="milestone";event.EntityID=id;if err=auditlog.NewWriter(tx).Write(r.Context(),event);err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if err=tx.Commit();err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusCreated,map[string]string{"milestone_id":id,"depends_on_milestone_id":depends})
}

func (h *Handler) removeMilestoneDependency(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context());id:=strings.TrimSpace(r.PathValue("milestoneID"));depends:=strings.TrimSpace(r.PathValue("dependsOnID"))
	if !ok||scope.Type!=authz.ScopeProject||!validOperationsUUID(scope.ProjectID)||!validOperationsUUID(id)||!validOperationsUUID(depends){writeOperationsError(w,http.StatusBadRequest);return}
	event:=auditlog.EventFromContext(r.Context(),"operations.milestone.dependency_removed",auditlog.OutcomeSuccess);if event.ActorType!=auditlog.ActorUser||!validOperationsUUID(event.ActorUserID){writeOperationsError(w,http.StatusUnauthorized);return}
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer tx.Rollback()
	var approved bool;err=tx.QueryRowContext(r.Context(),`SELECT workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,scope.ProjectID).Scan(&approved);if err!=nil{writeOperationsError(w,http.StatusNotFound);return};if !approved{writeOperationsError(w,http.StatusConflict);return}
	var before []byte;err=tx.QueryRowContext(r.Context(),`SELECT jsonb_build_object('milestone_id',milestone_id,'depends_on_milestone_id',depends_on_milestone_id,'created_at',created_at) FROM operations.milestone_dependencies WHERE milestone_id=$1::uuid AND depends_on_milestone_id=$2::uuid AND removed_at IS NULL FOR UPDATE`,id,depends).Scan(&before)
	if errors.Is(err,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	var after []byte;err=tx.QueryRowContext(r.Context(),`UPDATE operations.milestone_dependencies SET removed_at=CURRENT_TIMESTAMP,removed_by=$3::uuid WHERE milestone_id=$1::uuid AND depends_on_milestone_id=$2::uuid AND removed_at IS NULL RETURNING jsonb_build_object('milestone_id',milestone_id,'depends_on_milestone_id',depends_on_milestone_id,'removed_at',removed_at,'removed_by',removed_by)`,id,depends,event.ActorUserID).Scan(&after);if err!=nil{writeOperationsError(w,http.StatusConflict);return}
	bid,_:=json.Marshal(json.RawMessage(before));aid,_:=json.Marshal(json.RawMessage(after))
	if _,err=tx.ExecContext(r.Context(),`INSERT INTO operations.milestone_events(milestone_id,actor_user_id,event_type,before_state,after_state) VALUES($1::uuid,$2::uuid,'dependency_removed',$3::jsonb,$4::jsonb)`,id,event.ActorUserID,string(bid),string(aid));err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	event.EntityType="milestone";event.EntityID=id;if err=auditlog.NewWriter(tx).Write(r.Context(),event);err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if err=tx.Commit();err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusOK,map[string]string{"status":"removed"})
}
