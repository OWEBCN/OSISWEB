package operations

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type prokerRoleRequest struct { MembershipID string `json:"membership_id"`; RoleCode string `json:"role_code"`; Reason string `json:"reason"` }
type prokerRoleItem struct { ID string `json:"id"`; MembershipID string `json:"membership_id"`; MemberName string `json:"member_name"`; RoleCode string `json:"role_code"`; StartsAt string `json:"starts_at"`; EndsAt *string `json:"ends_at"`; EndedReason *string `json:"ended_reason"` }

func (h *Handler) listProkerRoles(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID){writeOperationsError(w,http.StatusBadRequest);return}
	rows,e:=h.db.QueryContext(r.Context(),`SELECT pr.id::text,pr.membership_id::text,m.full_name,pr.role_code,to_char(pr.starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),to_char(pr.ends_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),pr.ended_reason FROM operations.proker_roles pr JOIN organization.memberships ms ON ms.id=pr.membership_id JOIN organization.members m ON m.id=ms.member_id WHERE pr.proker_id=$1::uuid ORDER BY pr.starts_at,pr.role_code`,s.ProjectID);if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer rows.Close();items:=make([]prokerRoleItem,0)
	for rows.Next(){var v prokerRoleItem;var end,reason sql.NullString;if e=rows.Scan(&v.ID,&v.MembershipID,&v.MemberName,&v.RoleCode,&v.StartsAt,&end,&reason);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if end.Valid{v.EndsAt=&end.String};if reason.Valid{v.EndedReason=&reason.String};items=append(items,v)}
	if rows.Err()!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items})
}
func (h *Handler) assignProkerRole(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID){writeOperationsError(w,http.StatusBadRequest);return}
	var q prokerRoleRequest;if !decodeCommitteeJSON(w,r,&q){return};q.MembershipID=strings.TrimSpace(q.MembershipID);q.RoleCode=strings.TrimSpace(q.RoleCode)
	if !validOperationsUUID(q.MembershipID)||!oneOf(q.RoleCode,"ketua_pelaksana","wakil_pelaksana","sekretaris_proker"){writeOperationsError(w,http.StatusBadRequest);return}
	ev:=auditlog.EventFromContext(r.Context(),"operations.proker_role.assigned",auditlog.OutcomeSuccess);if ev.ActorType!=auditlog.ActorUser||!validOperationsUUID(ev.ActorUserID){writeOperationsError(w,http.StatusUnauthorized);return}
	tx,e:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer tx.Rollback()
	var periodID string;var approved bool;e=tx.QueryRowContext(r.Context(),`SELECT period_id::text,workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,s.ProjectID).Scan(&periodID,&approved);if errors.Is(e,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if !approved{writeOperationsError(w,http.StatusConflict);return}
	var active bool;e=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM organization.memberships WHERE id=$1::uuid AND period_id=$2::uuid AND status='active')`,q.MembershipID,periodID).Scan(&active);if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if !active{writeOperationsError(w,http.StatusBadRequest);return}
	var v prokerRoleItem;e=tx.QueryRowContext(r.Context(),`INSERT INTO operations.proker_roles(proker_id,period_id,membership_id,role_code,assigned_by) VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5::uuid) RETURNING id::text,membership_id::text,role_code,to_char(starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,s.ProjectID,periodID,q.MembershipID,q.RoleCode,ev.ActorUserID).Scan(&v.ID,&v.MembershipID,&v.RoleCode,&v.StartsAt);if e!=nil{writeOperationsError(w,http.StatusConflict);return}
	a,_:=json.Marshal(v);if _,e=tx.ExecContext(r.Context(),`INSERT INTO operations.proker_role_events(proker_id,proker_role_id,actor_user_id,event_type,after_state) VALUES($1::uuid,$2::uuid,$3::uuid,'assigned',$4::jsonb)`,s.ProjectID,v.ID,ev.ActorUserID,string(a));e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	ev.EntityType="proker_role";ev.EntityID=v.ID;if e=auditlog.NewWriter(tx).Write(r.Context(),ev);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if e=tx.Commit();e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusCreated,v)
}
func (h *Handler) endProkerRole(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());id:=strings.TrimSpace(r.PathValue("roleID"));if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID)||!validOperationsUUID(id){writeOperationsError(w,http.StatusBadRequest);return}
	var q prokerRoleRequest;if !decodeCommitteeJSON(w,r,&q){return};q.Reason=strings.TrimSpace(q.Reason);if len(q.Reason)<10||len(q.Reason)>1000{writeOperationsError(w,http.StatusBadRequest);return}
	ev:=auditlog.EventFromContext(r.Context(),"operations.proker_role.ended",auditlog.OutcomeSuccess);if ev.ActorType!=auditlog.ActorUser||!validOperationsUUID(ev.ActorUserID){writeOperationsError(w,http.StatusUnauthorized);return}
	tx,e:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer tx.Rollback()
	var approved bool;e=tx.QueryRowContext(r.Context(),`SELECT workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,s.ProjectID).Scan(&approved);if e!=nil{writeOperationsError(w,http.StatusNotFound);return};if !approved{writeOperationsError(w,http.StatusConflict);return}
	var before []byte;e=tx.QueryRowContext(r.Context(),`SELECT jsonb_build_object('id',id,'membership_id',membership_id,'role_code',role_code,'starts_at',starts_at) FROM operations.proker_roles WHERE id=$1::uuid AND proker_id=$2::uuid AND ends_at IS NULL FOR UPDATE`,id,s.ProjectID).Scan(&before);if errors.Is(e,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	var after []byte;e=tx.QueryRowContext(r.Context(),`UPDATE operations.proker_roles SET ends_at=CURRENT_TIMESTAMP,ended_by=$3::uuid,ended_reason=$4 WHERE id=$1::uuid AND proker_id=$2::uuid AND ends_at IS NULL RETURNING jsonb_build_object('id',id,'membership_id',membership_id,'role_code',role_code,'ends_at',ends_at,'ended_by',ended_by,'ended_reason',ended_reason)`,id,s.ProjectID,ev.ActorUserID,q.Reason).Scan(&after);if e!=nil{writeOperationsError(w,http.StatusConflict);return}
	if _,e=tx.ExecContext(r.Context(),`INSERT INTO operations.proker_role_events(proker_id,proker_role_id,actor_user_id,event_type,before_state,after_state) VALUES($1::uuid,$2::uuid,$3::uuid,'ended',$4::jsonb,$5::jsonb)`,s.ProjectID,id,ev.ActorUserID,string(before),string(after));e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	ev.EntityType="proker_role";ev.EntityID=id;if e=auditlog.NewWriter(tx).Write(r.Context(),ev);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};if e=tx.Commit();e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusOK,map[string]string{"status":"ended"})
}

type eligibleProkerMember struct { MembershipID string `json:"membership_id"`; FullName string `json:"full_name"` }
func(h *Handler)listProkerEligibleMembers(w http.ResponseWriter,r *http.Request){
	s,ok:=authz.ScopeFromContext(r.Context());if !ok||s.Type!=authz.ScopeProject||!validOperationsUUID(s.ProjectID){writeOperationsError(w,http.StatusBadRequest);return}
	var periodID string;e:=h.db.QueryRowContext(r.Context(),`SELECT period_id::text FROM operations.prokers WHERE id=$1::uuid`,s.ProjectID).Scan(&periodID);if errors.Is(e,sql.ErrNoRows){writeOperationsError(w,http.StatusNotFound);return};if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return}
	rows,e:=h.db.QueryContext(r.Context(),`SELECT ms.id::text,m.full_name FROM organization.memberships ms JOIN organization.members m ON m.id=ms.member_id WHERE ms.period_id=$1::uuid AND ms.status='active' ORDER BY m.full_name,ms.id LIMIT 500`,periodID);if e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};defer rows.Close();items:=make([]eligibleProkerMember,0)
	for rows.Next(){var v eligibleProkerMember;if e=rows.Scan(&v.MembershipID,&v.FullName);e!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};items=append(items,v)}
	if rows.Err()!=nil{writeOperationsError(w,http.StatusServiceUnavailable);return};writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items})
}
