package operations

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type committeeSectionRequest struct {
	Name string `json:"name"`
	Description string `json:"description"`
	SortOrder int `json:"sort_order"`
}
type committeeMemberRequest struct {
	MembershipID string `json:"membership_id"`
	SectionID *string `json:"section_id"`
	RoleLabel string `json:"role_label"`
	IsPersonInCharge bool `json:"is_person_in_charge"`
}
type committeeSection struct {
	ID string `json:"id"`
	ProkerID string `json:"proker_id"`
	Name string `json:"name"`
	Description string `json:"description"`
	SortOrder int `json:"sort_order"`
}
type committeeMember struct {
	ID string `json:"id"`
	ProkerID string `json:"proker_id"`
	MembershipID string `json:"membership_id"`
	MemberName string `json:"member_name"`
	MemberNumber *string `json:"member_number"`
	SectionID *string `json:"section_id"`
	SectionName *string `json:"section_name"`
	RoleLabel string `json:"role_label"`
	IsPersonInCharge bool `json:"is_person_in_charge"`
	StartsAt string `json:"starts_at"`
	EndsAt *string `json:"ends_at"`
}

func decodeCommitteeJSON(w http.ResponseWriter,r *http.Request,dst any) bool {
	r.Body=http.MaxBytesReader(w,r.Body,64*1024)
	d:=json.NewDecoder(r.Body); d.DisallowUnknownFields()
	if err:=d.Decode(dst); err!=nil { writeOperationsError(w,http.StatusBadRequest); return false }
	if err:=d.Decode(&struct{}{}); !errors.Is(err,io.EOF) { writeOperationsError(w,http.StatusBadRequest); return false }
	return true
}

func (h *Handler) listProkerCommittee(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	if !ok || scope.Type!=authz.ScopeProject || !validOperationsUUID(scope.ProjectID) { writeOperationsError(w,http.StatusServiceUnavailable); return }
	sections:=make([]committeeSection,0)
	rows,err:=h.db.QueryContext(r.Context(),`SELECT id::text,proker_id::text,name,description,sort_order FROM operations.committee_sections WHERE proker_id=$1::uuid ORDER BY sort_order,name,id`,scope.ProjectID)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	for rows.Next() { var x committeeSection; if err=rows.Scan(&x.ID,&x.ProkerID,&x.Name,&x.Description,&x.SortOrder); err!=nil { rows.Close(); writeOperationsError(w,http.StatusServiceUnavailable); return }; sections=append(sections,x) }
	if err=rows.Err(); err!=nil { rows.Close(); writeOperationsError(w,http.StatusServiceUnavailable); return }; rows.Close()
	members:=make([]committeeMember,0)
	rows,err=h.db.QueryContext(r.Context(),`
		SELECT cm.id::text,cm.proker_id::text,cm.membership_id::text,m.full_name,m.member_number,
		       cm.section_id::text,cs.name,cm.role_label,cm.is_person_in_charge,
		       to_char(cm.starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       to_char(cm.ends_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.committee_members cm
		JOIN organization.memberships ms ON ms.id=cm.membership_id AND ms.period_id=cm.period_id
		JOIN organization.members m ON m.id=ms.member_id
		LEFT JOIN operations.committee_sections cs ON cs.id=cm.section_id
		WHERE cm.proker_id=$1::uuid ORDER BY cm.ends_at NULLS FIRST,m.full_name,cm.id
	`,scope.ProjectID)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	for rows.Next() {
		var x committeeMember; var number,sectionID,sectionName,ends sql.NullString
		if err=rows.Scan(&x.ID,&x.ProkerID,&x.MembershipID,&x.MemberName,&number,&sectionID,&sectionName,&x.RoleLabel,&x.IsPersonInCharge,&x.StartsAt,&ends); err!=nil { rows.Close(); writeOperationsError(w,http.StatusServiceUnavailable); return }
		if number.Valid { x.MemberNumber=&number.String }; if sectionID.Valid { x.SectionID=&sectionID.String }; if sectionName.Valid { x.SectionName=&sectionName.String }; if ends.Valid { x.EndsAt=&ends.String }
		members=append(members,x)
	}
	if err=rows.Err(); err!=nil { rows.Close(); writeOperationsError(w,http.StatusServiceUnavailable); return }; rows.Close()
	writeOperationsJSON(w,http.StatusOK,map[string]any{"sections":sections,"members":members})
}

func (h *Handler) createProkerCommitteeSection(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	if !ok || scope.Type!=authz.ScopeProject || !validOperationsUUID(scope.ProjectID) { writeOperationsError(w,http.StatusBadRequest); return }
	var req committeeSectionRequest
	if !decodeCommitteeJSON(w,r,&req) { return }
	req.Name=strings.TrimSpace(req.Name); req.Description=strings.TrimSpace(req.Description)
	if req.Name=="" || len(req.Name)>120 || len(req.Description)>5000 || req.SortOrder<0 || req.SortOrder>10000 { writeOperationsError(w,http.StatusBadRequest); return }
	event:=auditlog.EventFromContext(r.Context(),"operations.committee.section_created",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable}); if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }; defer tx.Rollback()
	var approved bool
	err=tx.QueryRowContext(r.Context(),`SELECT workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,scope.ProjectID).Scan(&approved)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }; if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }; if !approved { writeOperationsError(w,http.StatusConflict); return }
	var item committeeSection
	err=tx.QueryRowContext(r.Context(),`INSERT INTO operations.committee_sections(proker_id,name,description,sort_order) VALUES($1::uuid,$2,$3,$4) RETURNING id::text,proker_id::text,name,description,sort_order`,scope.ProjectID,req.Name,req.Description,req.SortOrder).Scan(&item.ID,&item.ProkerID,&item.Name,&item.Description,&item.SortOrder)
	if err!=nil { writeOperationsError(w,http.StatusConflict); return }
	after,_:=json.Marshal(item)
	if _,err=tx.ExecContext(r.Context(),`INSERT INTO operations.committee_events(proker_id,section_id,actor_user_id,event_type,after_state) VALUES($1::uuid,$2::uuid,$3::uuid,'section_created',$4::jsonb)`,scope.ProjectID,item.ID,event.ActorUserID,string(after)); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	event.EntityType="committee_section"; event.EntityID=item.ID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusCreated,item)
}

func (h *Handler) assignProkerCommitteeMember(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	if !ok || scope.Type!=authz.ScopeProject || !validOperationsUUID(scope.ProjectID) { writeOperationsError(w,http.StatusBadRequest); return }
	var req committeeMemberRequest
	if !decodeCommitteeJSON(w,r,&req) { return }
	req.MembershipID=strings.TrimSpace(req.MembershipID); req.RoleLabel=strings.TrimSpace(req.RoleLabel)
	if !validOperationsUUID(req.MembershipID) || req.RoleLabel=="" || len(req.RoleLabel)>100 || (req.SectionID!=nil && !validOperationsUUID(strings.TrimSpace(*req.SectionID))) { writeOperationsError(w,http.StatusBadRequest); return }
	event:=auditlog.EventFromContext(r.Context(),"operations.committee.member_assigned",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable}); if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }; defer tx.Rollback()
	var periodID string; var approved bool
	err=tx.QueryRowContext(r.Context(),`SELECT period_id::text,workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE`,scope.ProjectID).Scan(&periodID,&approved)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }; if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }; if !approved { writeOperationsError(w,http.StatusConflict); return }
	var active bool
	err=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM organization.memberships ms JOIN organization.members m ON m.id=ms.member_id WHERE ms.id=$1::uuid AND ms.period_id=$2::uuid AND ms.status='active' AND m.status='active')`,req.MembershipID,periodID).Scan(&active)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }; if !active { writeOperationsError(w,http.StatusBadRequest); return }
	if req.SectionID!=nil {
		var exists bool; err=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM operations.committee_sections WHERE id=$1::uuid AND proker_id=$2::uuid)`,strings.TrimSpace(*req.SectionID),scope.ProjectID).Scan(&exists)
		if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }; if !exists { writeOperationsError(w,http.StatusBadRequest); return }
	}
	var item committeeMember; var number,sectionID,sectionName sql.NullString
	err=tx.QueryRowContext(r.Context(),`
		INSERT INTO operations.committee_members(proker_id,period_id,membership_id,section_id,role_label,is_person_in_charge,assigned_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6,$7::uuid)
		RETURNING id::text,proker_id::text,membership_id::text,section_id::text,role_label,is_person_in_charge,to_char(starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`,scope.ProjectID,periodID,req.MembershipID,nullableString(req.SectionID),req.RoleLabel,req.IsPersonInCharge,event.ActorUserID).Scan(&item.ID,&item.ProkerID,&item.MembershipID,&sectionID,&item.RoleLabel,&item.IsPersonInCharge,&item.StartsAt)
	if err!=nil { writeOperationsError(w,http.StatusConflict); return }
	item.SectionID=nil; if sectionID.Valid { item.SectionID=&sectionID.String }
	err=tx.QueryRowContext(r.Context(),`SELECT m.full_name,m.member_number,cs.name FROM organization.memberships ms JOIN organization.members m ON m.id=ms.member_id LEFT JOIN operations.committee_sections cs ON cs.id=$2::uuid WHERE ms.id=$1::uuid`,req.MembershipID,nullableString(req.SectionID)).Scan(&item.MemberName,&number,&sectionName)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }; if number.Valid { item.MemberNumber=&number.String }; if sectionName.Valid { item.SectionName=&sectionName.String }
	after,_:=json.Marshal(item)
	if _,err=tx.ExecContext(r.Context(),`INSERT INTO operations.committee_events(proker_id,committee_member_id,actor_user_id,event_type,after_state) VALUES($1::uuid,$2::uuid,$3::uuid,'member_assigned',$4::jsonb)`,scope.ProjectID,item.ID,event.ActorUserID,string(after)); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	event.EntityType="committee_member"; event.EntityID=item.ID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusCreated,item)
}

func (h *Handler) endProkerCommitteeMember(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context()); memberID:=strings.TrimSpace(r.PathValue("committeeMemberID"))
	if !ok || scope.Type!=authz.ScopeProject || !validOperationsUUID(scope.ProjectID) || !validOperationsUUID(memberID) { writeOperationsError(w,http.StatusBadRequest); return }
	event:=auditlog.EventFromContext(r.Context(),"operations.committee.member_ended",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable}); if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }; defer tx.Rollback()
	var approved bool
	err=tx.QueryRowContext(r.Context(),"SELECT workflow_status='approved' FROM operations.prokers WHERE id=$1::uuid FOR UPDATE",scope.ProjectID).Scan(&approved)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if !approved { writeOperationsError(w,http.StatusConflict); return }
	var before []byte
	err=tx.QueryRowContext(r.Context(),`SELECT jsonb_build_object('id',id,'membership_id',membership_id,'section_id',section_id,'role_label',role_label,'is_person_in_charge',is_person_in_charge,'starts_at',starts_at,'ends_at',ends_at) FROM operations.committee_members WHERE id=$1::uuid AND proker_id=$2::uuid AND ends_at IS NULL FOR UPDATE`,memberID,scope.ProjectID).Scan(&before)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }; if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	var after []byte
	err=tx.QueryRowContext(r.Context(),`UPDATE operations.committee_members SET ends_at=CURRENT_TIMESTAMP,ended_by=$3::uuid WHERE id=$1::uuid AND proker_id=$2::uuid AND ends_at IS NULL RETURNING jsonb_build_object('id',id,'membership_id',membership_id,'section_id',section_id,'role_label',role_label,'is_person_in_charge',is_person_in_charge,'starts_at',starts_at,'ends_at',ends_at,'ended_by',ended_by)`,memberID,scope.ProjectID,event.ActorUserID).Scan(&after)
	if err!=nil { writeOperationsError(w,http.StatusConflict); return }
	if _,err=tx.ExecContext(r.Context(),`INSERT INTO operations.committee_events(proker_id,committee_member_id,actor_user_id,event_type,before_state,after_state) VALUES($1::uuid,$2::uuid,$3::uuid,'member_ended',$4::jsonb,$5::jsonb)`,scope.ProjectID,memberID,event.ActorUserID,string(before),string(after)); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	event.EntityType="committee_member"; event.EntityID=memberID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusOK,map[string]string{"id":memberID,"status":"ended"})
}
