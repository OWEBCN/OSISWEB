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

type activityRequest struct {
	Title string `json:"title"`
	Concept string `json:"concept"`
	StartsAt *string `json:"starts_at"`
	EndsAt *string `json:"ends_at"`
	Venue string `json:"venue"`
	Status string `json:"status"`
	ExpectedUpdatedAt string `json:"expected_updated_at,omitempty"`
}
type activityItem struct {
	ID string `json:"id"`
	ProkerID string `json:"proker_id"`
	Title string `json:"title"`
	Concept string `json:"concept"`
	StartsAt *string `json:"starts_at"`
	EndsAt *string `json:"ends_at"`
	Venue string `json:"venue"`
	Status string `json:"status"`
	ReadinessPercent int `json:"readiness_percent"`
	UpdatedAt string `json:"updated_at"`
}
type activityNeedRequest struct {
	ItemName string `json:"item_name"`
	Description string `json:"description"`
	Quantity *float64 `json:"quantity"`
	Unit string `json:"unit"`
	Status string `json:"status"`
	ResponsibleMembershipID *string `json:"responsible_membership_id"`
	ExpectedUpdatedAt string `json:"expected_updated_at,omitempty"`
}
type activityNeedItem struct {
	ID string `json:"id"`
	ItemName string `json:"item_name"`
	Description string `json:"description"`
	Quantity *float64 `json:"quantity"`
	Unit *string `json:"unit"`
	Status string `json:"status"`
	ResponsibleMembershipID *string `json:"responsible_membership_id"`
	UpdatedAt string `json:"updated_at,omitempty"`
}
type rundownRequest struct {
	Title string `json:"title"`
	Description string `json:"description"`
	StartsAt *string `json:"starts_at"`
	EndsAt *string `json:"ends_at"`
	Location string `json:"location"`
	SortOrder int `json:"sort_order"`
	ExpectedUpdatedAt string `json:"expected_updated_at,omitempty"`
}
type rundownItem struct {
	ID string `json:"id"`
	Title string `json:"title"`
	Description string `json:"description"`
	StartsAt *string `json:"starts_at"`
	EndsAt *string `json:"ends_at"`
	Location string `json:"location"`
	SortOrder int `json:"sort_order"`
	UpdatedAt string `json:"updated_at"`
}
func scanActivity(row interface{Scan(...any)error})(activityItem,error){
	var v activityItem;var start,end sql.NullString
	err:=row.Scan(&v.ID,&v.ProkerID,&v.Title,&v.Concept,&start,&end,&v.Venue,&v.Status,&v.ReadinessPercent,&v.UpdatedAt)
	if start.Valid{v.StartsAt=&start.String};if end.Valid{v.EndsAt=&end.String};return v,err
}
const activitySelect=`SELECT id::text,proker_id::text,title,concept,
to_char(starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
to_char(ends_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
venue,status,readiness_percent,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
FROM operations.activities`

func (h *Handler) listProkerActivities(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID){writeOperationsError(w,http.StatusBadRequest);return}
	rows,err:=h.db.QueryContext(r.Context(),activitySelect+` WHERE proker_id=$1::uuid ORDER BY starts_at NULLS LAST,created_at`,s.ProjectID);if err!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer rows.Close()
	items:=make([]activityItem,0);for rows.Next(){v,e:=scanActivity(rows);if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};items=append(items,v)}
	if rows.Err()!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items})
}
func (h *Handler) createProkerActivity(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID){writeOperationsError(w,http.StatusBadRequest);return}
	var q activityRequest;if !decodeCommitteeJSON(w,r,&q){return};q.Title=strings.TrimSpace(q.Title);q.Concept=strings.TrimSpace(q.Concept);q.Venue=strings.TrimSpace(q.Venue)
	if q.Title==""||len(q.Title)>180||len(q.Concept)>10000||len(q.Venue)>500{writeOperationsError(w,http.StatusBadRequest);return}
	start,e:=parseOptionalTimestamp(q.StartsAt);if e!=nil{writeOperationsError(w,http.StatusBadRequest);return};end,e:=parseOptionalTimestamp(q.EndsAt);if e!=nil{writeOperationsError(w,http.StatusBadRequest);return}
	if start!=nil&&end!=nil&&end.(time.Time).Before(start.(time.Time)){writeOperationsError(w,http.StatusBadRequest);return}
	ev:=auditlog.EventFromContext(r.Context(),"operations.activity.created",auditlog.OutcomeSuccess);if ev.ActorType!=auditlog.ActorUser||!validOperationsUUID(ev.ActorUserID){writeOperationsError(w,http.StatusUnauthorized);return}
	tx,e:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer tx.Rollback()
	var periodID string;var approved bool;e=tx.QueryRowContext(r.Context(),`SELECT period_id::text,workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,s.ProjectID).Scan(&periodID,&approved)
	if errors.Is(e,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if !approved{writeOperationsError(w,http.StatusConflict);return}
	var v activityItem;var st,en sql.NullString
	e=tx.QueryRowContext(r.Context(),`INSERT INTO operations.activities(proker_id,period_id,title,concept,starts_at,ends_at,venue,created_by) VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8::uuid) RETURNING id::text,proker_id::text,title,concept,to_char(starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),to_char(ends_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),venue,status,readiness_percent,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,s.ProjectID,periodID,q.Title,q.Concept,start,end,q.Venue,ev.ActorUserID).Scan(&v.ID,&v.ProkerID,&v.Title,&v.Concept,&st,&en,&v.Venue,&v.Status,&v.ReadinessPercent,&v.UpdatedAt)
	if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if st.Valid{v.StartsAt=&st.String};if en.Valid{v.EndsAt=&en.String}
	a,_:=json.Marshal(v);if _,e=tx.ExecContext(r.Context(),`INSERT INTO operations.activity_events(activity_id,actor_user_id,event_type,after_state) VALUES($1::uuid,$2::uuid,'activity_created',$3::jsonb)`,v.ID,ev.ActorUserID,string(a));e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	ev.EntityType="activity";ev.EntityID=v.ID;if e=auditlog.NewWriter(tx).Write(r.Context(),ev);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if e=tx.Commit();e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusCreated,v)
}
func (h *Handler) updateProkerActivity(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());id:=strings.TrimSpace(r.PathValue("activityID"));if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID)||!validOperationsUUID(id){writeOperationsError(w,http.StatusBadRequest);return}
	var q activityRequest;if !decodeCommitteeJSON(w,r,&q){return};q.Title=strings.TrimSpace(q.Title);q.Concept=strings.TrimSpace(q.Concept);q.Venue=strings.TrimSpace(q.Venue);q.Status=strings.TrimSpace(q.Status)
	if q.Title==""||len(q.Title)>180||len(q.Concept)>10000||len(q.Venue)>500||!oneOf(q.Status,"planned","preparing","ready","running","completed","cancelled")||q.ExpectedUpdatedAt==""{writeOperationsError(w,http.StatusBadRequest);return}
	if _,e:=time.Parse(time.RFC3339Nano,q.ExpectedUpdatedAt);e!=nil{writeOperationsError(w,http.StatusBadRequest);return}
	start,e:=parseOptionalTimestamp(q.StartsAt);if e!=nil{writeOperationsError(w,http.StatusBadRequest);return};end,e:=parseOptionalTimestamp(q.EndsAt);if e!=nil{writeOperationsError(w,http.StatusBadRequest);return};if start!=nil&&end!=nil&&end.(time.Time).Before(start.(time.Time)){writeOperationsError(w,http.StatusBadRequest);return}
	ev:=auditlog.EventFromContext(r.Context(),"operations.activity.updated",auditlog.OutcomeSuccess);if ev.ActorType!=auditlog.ActorUser||!validOperationsUUID(ev.ActorUserID){writeOperationsError(w,http.StatusUnauthorized);return}
	tx,e:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer tx.Rollback()
	var approved bool;e=tx.QueryRowContext(r.Context(),`SELECT workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,s.ProjectID).Scan(&approved);if e!=nil{writeOperationsError(w,http.StatusNotFound);return};if !approved{writeOperationsError(w,http.StatusConflict);return}
	before,e:=scanActivity(tx.QueryRowContext(r.Context(),activitySelect+` WHERE id=$1::uuid AND proker_id=$2::uuid FOR UPDATE`,id,s.ProjectID));if errors.Is(e,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	if oneOf(q.Status,"ready","running","completed") && before.ReadinessPercent<100 { writeOperationsError(w,http.StatusConflict); return }
	v,e:=scanActivity(tx.QueryRowContext(r.Context(),`UPDATE operations.activities SET title=$3,concept=$4,starts_at=$5,ends_at=$6,venue=$7,status=$8,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND proker_id=$2::uuid AND updated_at=$9::timestamptz RETURNING id::text,proker_id::text,title,concept,to_char(starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),to_char(ends_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),venue,status,readiness_percent,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,id,s.ProjectID,q.Title,q.Concept,start,end,q.Venue,q.Status,q.ExpectedUpdatedAt))
	if errors.Is(e,sql.ErrNoRows){writeOperationsError(w,http.StatusConflict);return};if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	b,_:=json.Marshal(before);a,_:=json.Marshal(v);if _,e=tx.ExecContext(r.Context(),`INSERT INTO operations.activity_events(activity_id,actor_user_id,event_type,before_state,after_state) VALUES($1::uuid,$2::uuid,'activity_updated',$3::jsonb,$4::jsonb)`,id,ev.ActorUserID,string(b),string(a));e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	ev.EntityType="activity";ev.EntityID=id;if e=auditlog.NewWriter(tx).Write(r.Context(),ev);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if e=tx.Commit();e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusOK,v)
}
func oneOf(v string,allowed ...string)bool{for _,x:=range allowed{if v==x{return true}};return false}

func (h *Handler) listActivityNeeds(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());id:=strings.TrimSpace(r.PathValue("activityID"));if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID)||!validOperationsUUID(id){writeOperationsError(w,http.StatusBadRequest);return}
	rows,e:=h.db.QueryContext(r.Context(),`SELECT n.id::text,n.item_name,n.description,n.quantity::float8,n.unit,n.status,n.responsible_membership_id::text,to_char(n.updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM operations.activity_needs n JOIN operations.activities a ON a.id=n.activity_id WHERE a.id=$1::uuid AND a.proker_id=$2::uuid ORDER BY n.created_at,n.id`,id,s.ProjectID);if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer rows.Close();items:=make([]activityNeedItem,0)
	for rows.Next(){var v activityNeedItem;var qty sql.NullFloat64;var unit,owner sql.NullString;if e=rows.Scan(&v.ID,&v.ItemName,&v.Description,&qty,&unit,&v.Status,&owner,&v.UpdatedAt);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if qty.Valid{v.Quantity=&qty.Float64};if unit.Valid{v.Unit=&unit.String};if owner.Valid{v.ResponsibleMembershipID=&owner.String};items=append(items,v)}
	if rows.Err()!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items})
}
func (h *Handler) createActivityNeed(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());id:=strings.TrimSpace(r.PathValue("activityID"));if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID)||!validOperationsUUID(id){writeOperationsError(w,http.StatusBadRequest);return}
	var q activityNeedRequest;if !decodeCommitteeJSON(w,r,&q){return};q.ItemName=strings.TrimSpace(q.ItemName);q.Status=strings.TrimSpace(q.Status);q.Unit=strings.TrimSpace(q.Unit)
	if q.ItemName==""||len(q.ItemName)>160||len(q.Description)>5000||!oneOf(q.Status,"needed","requested","available","fulfilled","cancelled")||(q.Quantity!=nil&&*q.Quantity<=0){writeOperationsError(w,http.StatusBadRequest);return}
	ev:=auditlog.EventFromContext(r.Context(),"operations.activity.need_created",auditlog.OutcomeSuccess);if ev.ActorType!=auditlog.ActorUser||!validOperationsUUID(ev.ActorUserID){writeOperationsError(w,http.StatusUnauthorized);return}
	tx,e:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer tx.Rollback()
	var periodID string;var approved bool;e=tx.QueryRowContext(r.Context(),`SELECT a.period_id::text,p.workflow_status='approved' FROM operations.activities a JOIN operations.prokers p ON p.id=a.proker_id WHERE a.id=$1::uuid AND a.proker_id=$2::uuid FOR UPDATE OF p`,id,s.ProjectID).Scan(&periodID,&approved);if errors.Is(e,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if !approved{writeOperationsError(w,http.StatusConflict);return}
	if q.ResponsibleMembershipID!=nil { var active bool;e=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM organization.memberships WHERE id=$1::uuid AND period_id=$2::uuid AND status='active')`,*q.ResponsibleMembershipID,periodID).Scan(&active);if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if !active{writeOperationsError(w,http.StatusBadRequest);return} }
	var v activityNeedItem;var qty sql.NullFloat64;var unit,owner sql.NullString
	e=tx.QueryRowContext(r.Context(),`INSERT INTO operations.activity_needs(activity_id,period_id,item_name,description,quantity,unit,status,responsible_membership_id) VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8::uuid) RETURNING id::text,item_name,description,quantity::float8,unit,status,responsible_membership_id::text,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,id,periodID,q.ItemName,q.Description,q.Quantity,nullIfBlank(q.Unit),defaultNeedStatus(q.Status),nullableUUID(q.ResponsibleMembershipID)).Scan(&v.ID,&v.ItemName,&v.Description,&qty,&unit,&v.Status,&owner,&v.UpdatedAt)
	if e!=nil{writeOperationsError(w,http.StatusBadRequest);return};if qty.Valid{v.Quantity=&qty.Float64};if unit.Valid{v.Unit=&unit.String};if owner.Valid{v.ResponsibleMembershipID=&owner.String}
	var readiness int;e=tx.QueryRowContext(r.Context(),`SELECT CASE WHEN count(*) FILTER(WHERE status<>'cancelled')=0 THEN 0 ELSE round(100.0*count(*) FILTER(WHERE status IN ('available','fulfilled'))/count(*) FILTER(WHERE status<>'cancelled'))::int END FROM operations.activity_needs WHERE activity_id=$1::uuid`,id).Scan(&readiness);if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	if _,e=tx.ExecContext(r.Context(),`UPDATE operations.activities SET readiness_percent=$2::smallint,updated_at=CURRENT_TIMESTAMP,status=CASE WHEN status='ready' AND $2::smallint<100::smallint THEN 'preparing' ELSE status END WHERE id=$1::uuid`,id,readiness);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	a,_:=json.Marshal(v);if _,e=tx.ExecContext(r.Context(),`INSERT INTO operations.activity_events(activity_id,actor_user_id,event_type,after_state) VALUES($1::uuid,$2::uuid,'need_created',$3::jsonb)`,id,ev.ActorUserID,string(a));e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	ev.EntityType="activity_need";ev.EntityID=v.ID;if e=auditlog.NewWriter(tx).Write(r.Context(),ev);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if e=tx.Commit();e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusCreated,v)
}
func nullIfBlank(s string)any{if strings.TrimSpace(s)==""{return nil};return strings.TrimSpace(s)}
func nullableUUID(v *string)any{if v==nil||strings.TrimSpace(*v)==""{return nil};return strings.TrimSpace(*v)}
func defaultNeedStatus(s string)string{if s==""{return "needed"};return s}

func (h *Handler) listActivityRundown(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());id:=strings.TrimSpace(r.PathValue("activityID"));if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID)||!validOperationsUUID(id){writeOperationsError(w,http.StatusBadRequest);return}
	rows,e:=h.db.QueryContext(r.Context(),`SELECT x.id::text,x.title,x.description,to_char(x.starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),to_char(x.ends_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),x.location,x.sort_order,to_char(x.updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM operations.activity_rundown_items x JOIN operations.activities a ON a.id=x.activity_id WHERE a.id=$1::uuid AND a.proker_id=$2::uuid ORDER BY x.sort_order,x.starts_at NULLS LAST,x.id`,id,s.ProjectID);if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer rows.Close();items:=make([]rundownItem,0)
	for rows.Next(){var v rundownItem;var start,end sql.NullString;if e=rows.Scan(&v.ID,&v.Title,&v.Description,&start,&end,&v.Location,&v.SortOrder,&v.UpdatedAt);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if start.Valid{v.StartsAt=&start.String};if end.Valid{v.EndsAt=&end.String};items=append(items,v)}
	if rows.Err()!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items})
}
func (h *Handler) createActivityRundown(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());id:=strings.TrimSpace(r.PathValue("activityID"));if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID)||!validOperationsUUID(id){writeOperationsError(w,http.StatusBadRequest);return}
	var q rundownRequest;if !decodeCommitteeJSON(w,r,&q){return};q.Title=strings.TrimSpace(q.Title);q.Location=strings.TrimSpace(q.Location);if q.Title==""||len(q.Title)>180||len(q.Description)>5000||len(q.Location)>500||q.SortOrder<0{writeOperationsError(w,http.StatusBadRequest);return}
	start,e:=parseOptionalTimestamp(q.StartsAt);if e!=nil{writeOperationsError(w,http.StatusBadRequest);return};end,e:=parseOptionalTimestamp(q.EndsAt);if e!=nil{writeOperationsError(w,http.StatusBadRequest);return};if start!=nil&&end!=nil&&end.(time.Time).Before(start.(time.Time)){writeOperationsError(w,http.StatusBadRequest);return}
	ev:=auditlog.EventFromContext(r.Context(),"operations.activity.rundown_created",auditlog.OutcomeSuccess);if ev.ActorType!=auditlog.ActorUser||!validOperationsUUID(ev.ActorUserID){writeOperationsError(w,http.StatusUnauthorized);return}
	tx,e:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer tx.Rollback()
	var approved bool;e=tx.QueryRowContext(r.Context(),`SELECT p.workflow_status='approved' FROM operations.activities a JOIN operations.prokers p ON p.id=a.proker_id WHERE a.id=$1::uuid AND a.proker_id=$2::uuid FOR UPDATE OF p`,id,s.ProjectID).Scan(&approved);if errors.Is(e,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if !approved{writeOperationsError(w,http.StatusConflict);return}
	var v rundownItem;var st,en sql.NullString
	e=tx.QueryRowContext(r.Context(),`INSERT INTO operations.activity_rundown_items(activity_id,title,description,starts_at,ends_at,location,sort_order,created_by) VALUES($1::uuid,$2,$3,$4,$5,$6,$7,$8::uuid) RETURNING id::text,title,description,to_char(starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),to_char(ends_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),location,sort_order,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,id,q.Title,q.Description,start,end,q.Location,q.SortOrder,ev.ActorUserID).Scan(&v.ID,&v.Title,&v.Description,&st,&en,&v.Location,&v.SortOrder,&v.UpdatedAt);if e!=nil{writeOperationsError(w,http.StatusConflict);return};if st.Valid{v.StartsAt=&st.String};if en.Valid{v.EndsAt=&en.String}
	a,_:=json.Marshal(v);if _,e=tx.ExecContext(r.Context(),`INSERT INTO operations.activity_events(activity_id,actor_user_id,event_type,after_state) VALUES($1::uuid,$2::uuid,'rundown_created',$3::jsonb)`,id,ev.ActorUserID,string(a));e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	ev.EntityType="activity_rundown";ev.EntityID=v.ID;if e=auditlog.NewWriter(tx).Write(r.Context(),ev);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if e=tx.Commit();e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusCreated,v)
}

func (h *Handler) updateActivityNeed(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());activityID:=strings.TrimSpace(r.PathValue("activityID"));needID:=strings.TrimSpace(r.PathValue("needID"));if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID)||!validOperationsUUID(activityID)||!validOperationsUUID(needID){writeOperationsError(w,http.StatusBadRequest);return}
	var q activityNeedRequest;if !decodeCommitteeJSON(w,r,&q){return};q.ItemName=strings.TrimSpace(q.ItemName);q.Status=strings.TrimSpace(q.Status);q.Unit=strings.TrimSpace(q.Unit)
	if q.ItemName==""||len(q.ItemName)>160||len(q.Description)>5000||!oneOf(q.Status,"needed","requested","available","fulfilled","cancelled")||(q.Quantity!=nil&&*q.Quantity<=0)||q.ExpectedUpdatedAt==""{writeOperationsError(w,http.StatusBadRequest);return};if _,e:=time.Parse(time.RFC3339Nano,q.ExpectedUpdatedAt);e!=nil{writeOperationsError(w,http.StatusBadRequest);return}
	ev:=auditlog.EventFromContext(r.Context(),"operations.activity.need_updated",auditlog.OutcomeSuccess);if ev.ActorType!=auditlog.ActorUser||!validOperationsUUID(ev.ActorUserID){writeOperationsError(w,http.StatusUnauthorized);return}
	tx,e:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer tx.Rollback()
	var periodID string;var approved bool;e=tx.QueryRowContext(r.Context(),`SELECT a.period_id::text,p.workflow_status='approved' FROM operations.activities a JOIN operations.prokers p ON p.id=a.proker_id WHERE a.id=$1::uuid AND a.proker_id=$2::uuid FOR UPDATE OF p`,activityID,s.ProjectID).Scan(&periodID,&approved);if errors.Is(e,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if !approved{writeOperationsError(w,http.StatusConflict);return}
	if q.ResponsibleMembershipID!=nil { var active bool;e=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM organization.memberships WHERE id=$1::uuid AND period_id=$2::uuid AND status='active')`,*q.ResponsibleMembershipID,periodID).Scan(&active);if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if !active{writeOperationsError(w,http.StatusBadRequest);return} }
	var before []byte;e=tx.QueryRowContext(r.Context(),`SELECT jsonb_build_object('id',id,'item_name',item_name,'description',description,'quantity',quantity,'unit',unit,'status',status,'responsible_membership_id',responsible_membership_id,'updated_at',updated_at) FROM operations.activity_needs WHERE id=$1::uuid AND activity_id=$2::uuid FOR UPDATE`,needID,activityID).Scan(&before);if errors.Is(e,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	var v activityNeedItem;var qty sql.NullFloat64;var unit,owner sql.NullString;var updated string
	e=tx.QueryRowContext(r.Context(),`UPDATE operations.activity_needs SET item_name=$3,description=$4,quantity=$5,unit=$6,status=$7,responsible_membership_id=$8::uuid,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND activity_id=$2::uuid AND updated_at=$9::timestamptz RETURNING id::text,item_name,description,quantity::float8,unit,status,responsible_membership_id::text,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,needID,activityID,q.ItemName,q.Description,q.Quantity,nullIfBlank(q.Unit),q.Status,nullableUUID(q.ResponsibleMembershipID),q.ExpectedUpdatedAt).Scan(&v.ID,&v.ItemName,&v.Description,&qty,&unit,&v.Status,&owner,&updated)
	if errors.Is(e,sql.ErrNoRows){writeOperationsError(w,http.StatusConflict);return};if e!=nil{writeOperationsError(w,http.StatusBadRequest);return};if qty.Valid{v.Quantity=&qty.Float64};if unit.Valid{v.Unit=&unit.String};if owner.Valid{v.ResponsibleMembershipID=&owner.String};v.UpdatedAt=updated
	var readiness int;e=tx.QueryRowContext(r.Context(),`SELECT CASE WHEN count(*) FILTER(WHERE status<>'cancelled')=0 THEN 0 ELSE round(100.0*count(*) FILTER(WHERE status IN ('available','fulfilled'))/count(*) FILTER(WHERE status<>'cancelled'))::int END FROM operations.activity_needs WHERE activity_id=$1::uuid`,activityID).Scan(&readiness);if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	if _,e=tx.ExecContext(r.Context(),`UPDATE operations.activities SET readiness_percent=$2::smallint,updated_at=CURRENT_TIMESTAMP,status=CASE WHEN status='ready' AND $2::smallint<100::smallint THEN 'preparing' ELSE status END WHERE id=$1::uuid`,activityID,readiness);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	a,_:=json.Marshal(v);if _,e=tx.ExecContext(r.Context(),`INSERT INTO operations.activity_events(activity_id,actor_user_id,event_type,before_state,after_state) VALUES($1::uuid,$2::uuid,'need_updated',$3::jsonb,$4::jsonb)`,activityID,ev.ActorUserID,string(before),string(a));e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	ev.EntityType="activity_need";ev.EntityID=needID;if e=auditlog.NewWriter(tx).Write(r.Context(),ev);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if e=tx.Commit();e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusOK,map[string]any{"item":v,"readiness_percent":readiness})
}


// updateActivityRundown edits one rundown item with optimistic concurrency.
// Its event history is append-only and written in the same transaction.
func (h *Handler) updateActivityRundown(w http.ResponseWriter, r *http.Request) {
	s, ok := authz.ScopeFromContext(r.Context())
	activityID := strings.TrimSpace(r.PathValue("activityID"))
	itemID := strings.TrimSpace(r.PathValue("rundownID"))
	if !ok || s.Type != authz.ScopeProject || !validOperationsUUID(s.ProjectID) || !validOperationsUUID(activityID) || !validOperationsUUID(itemID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var q rundownRequest
	if !decodeCommitteeJSON(w, r, &q) { return }
	q.Title = strings.TrimSpace(q.Title)
	q.Location = strings.TrimSpace(q.Location)
	if q.Title == "" || len(q.Title) > 180 || len(q.Description) > 5000 || len(q.Location) > 500 || q.SortOrder < 0 || q.ExpectedUpdatedAt == "" {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	if _, err := time.Parse(time.RFC3339Nano, q.ExpectedUpdatedAt); err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	start, err := parseOptionalTimestamp(q.StartsAt)
	if err != nil { writeOperationsError(w, http.StatusBadRequest); return }
	end, err := parseOptionalTimestamp(q.EndsAt)
	if err != nil || (start != nil && end != nil && end.(time.Time).Before(start.(time.Time))) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	ev := auditlog.EventFromContext(r.Context(), "operations.activity.rundown_updated", auditlog.OutcomeSuccess)
	if ev.ActorType != auditlog.ActorUser || !validOperationsUUID(ev.ActorUserID) {
		writeOperationsError(w, http.StatusUnauthorized)
		return
	}
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	var approved bool
	err = tx.QueryRowContext(r.Context(), `SELECT p.workflow_status='approved' FROM operations.activities a JOIN operations.prokers p ON p.id=a.proker_id WHERE a.id=$1::uuid AND a.proker_id=$2::uuid FOR UPDATE OF p`, activityID, s.ProjectID).Scan(&approved)
	if errors.Is(err, sql.ErrNoRows) { writeOperationsError(w, http.StatusNotFound); return }
	if err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	if !approved { writeOperationsError(w, http.StatusConflict); return }
	var before []byte
	err = tx.QueryRowContext(r.Context(), `SELECT jsonb_build_object('id',id,'title',title,'description',description,'starts_at',starts_at,'ends_at',ends_at,'location',location,'sort_order',sort_order,'updated_at',updated_at) FROM operations.activity_rundown_items WHERE id=$1::uuid AND activity_id=$2::uuid FOR UPDATE`, itemID, activityID).Scan(&before)
	if errors.Is(err, sql.ErrNoRows) { writeOperationsError(w, http.StatusNotFound); return }
	if err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	var v rundownItem
	var st, en sql.NullString
	err = tx.QueryRowContext(r.Context(), `UPDATE operations.activity_rundown_items SET title=$3,description=$4,starts_at=$5,ends_at=$6,location=$7,sort_order=$8,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND activity_id=$2::uuid AND updated_at=$9::timestamptz RETURNING id::text,title,description,to_char(starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),to_char(ends_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),location,sort_order,to_char(updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`, itemID, activityID, q.Title, q.Description, start, end, q.Location, q.SortOrder, q.ExpectedUpdatedAt).Scan(&v.ID,&v.Title,&v.Description,&st,&en,&v.Location,&v.SortOrder,&v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) { writeOperationsError(w, http.StatusConflict); return }
	if err != nil { writeOperationsError(w, http.StatusConflict); return }
	if st.Valid { v.StartsAt = &st.String }
	if en.Valid { v.EndsAt = &en.String }
	after, _ := json.Marshal(v)
	if _, err = tx.ExecContext(r.Context(), `INSERT INTO operations.activity_events(activity_id,actor_user_id,event_type,before_state,after_state) VALUES($1::uuid,$2::uuid,'rundown_updated',$3::jsonb,$4::jsonb)`, activityID, ev.ActorUserID, string(before), string(after)); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable); return
	}
	ev.EntityType = "activity_rundown"
	ev.EntityID = itemID
	if err = auditlog.NewWriter(tx).Write(r.Context(), ev); err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	if err = tx.Commit(); err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	writeOperationsJSON(w, http.StatusOK, v)
}
