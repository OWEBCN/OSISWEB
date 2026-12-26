package operations

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type documentRequest struct {
	CorrespondenceID *string `json:"correspondence_id"`
	Title string `json:"title"`
	Category string `json:"category"`
	Description string `json:"description"`
}

type documentVersionRequest struct {
	FileName string `json:"file_name"`
	MediaType string `json:"media_type"`
	ByteSize *int64 `json:"byte_size"`
	ChecksumSHA256 *string `json:"checksum_sha256"`
	MetadataNote string `json:"metadata_note"`
}

var sha256Pattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

func decodeDocumentJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	return decodeOperationsJSON(w, r, target, 16*1024)
}
func (h *Handler) listDocuments(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	if !ok || scope.Type!=authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) { writeOperationsError(w,http.StatusServiceUnavailable); return }
	limit,offset,valid:=documentListPagination(r)
	if !valid { writeOperationsError(w,http.StatusBadRequest); return }
	rows,err:=h.db.QueryContext(r.Context(),`
		SELECT d.id::text,d.period_id::text,d.correspondence_id::text,d.title,d.category,d.description,
		       d.created_at::text,COUNT(v.id)::int,COALESCE(MAX(v.version_number),0)::int
		FROM operations.document_records d
		LEFT JOIN operations.document_versions v ON v.document_id=d.id
		WHERE d.period_id=$1::uuid
		GROUP BY d.id
		ORDER BY d.created_at DESC,d.id
		LIMIT $2 OFFSET $3
	`,scope.PeriodID,limit+1,offset)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer rows.Close()
	items:=make([]map[string]any,0,limit+1)
	for rows.Next() {
		var id,periodID,title,category,description,createdAt string
		var correspondenceID sql.NullString
		var versionCount,maxVersion int
		if err:=rows.Scan(&id,&periodID,&correspondenceID,&title,&category,&description,&createdAt,&versionCount,&maxVersion); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
		item:=map[string]any{"id":id,"period_id":periodID,"title":title,"category":category,"description":description,"created_at":createdAt,"version_count":versionCount,"latest_version":maxVersion}
		if correspondenceID.Valid { item["correspondence_id"]=correspondenceID.String }
		items=append(items,item)
	}
	if err:=rows.Err(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	hasMore:=len(items)>limit
	if hasMore { items=items[:limit] }
	w.Header().Set("Cache-Control","no-store")
	writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items,"limit":limit,"offset":offset,"has_more":hasMore})
}

func documentListPagination(r *http.Request) (limit,offset int,ok bool) {
	limit,offset=100,0
	query:=r.URL.Query()
	if len(query["limit"])>1||len(query["offset"])>1{return 0,0,false}
	if raw:=query.Get("limit"); raw!="" { parsed,err:=strconv.Atoi(raw); if err!=nil||parsed<1||parsed>100 { return 0,0,false }; limit=parsed }
	if raw:=query.Get("offset"); raw!="" { parsed,err:=strconv.Atoi(raw); if err!=nil||parsed<0||parsed>10000 { return 0,0,false }; offset=parsed }
	return limit,offset,true
}

func (h *Handler) createDocument(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	if !ok || scope.Type!=authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) { writeOperationsError(w,http.StatusServiceUnavailable); return }
	var request documentRequest
	if !decodeDocumentJSON(w,r,&request) { return }
	request.Title=strings.TrimSpace(request.Title)
	request.Category=strings.TrimSpace(request.Category)
	request.Description=strings.TrimSpace(request.Description)
	if request.Title=="" || len(request.Title)>240 || request.Category=="" || len(request.Category)>48 || len(request.Description)>8000 {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	if request.CorrespondenceID!=nil {
		value:=strings.TrimSpace(*request.CorrespondenceID)
		if value=="" { request.CorrespondenceID=nil } else if !validOperationsUUID(value) { writeOperationsError(w,http.StatusBadRequest); return } else { request.CorrespondenceID=&value }
	}
	event:=auditlog.EventFromContext(r.Context(),"secretariat.document.created",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable})
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	if err:=lockWritablePeriod(r.Context(),tx,scope.PeriodID); err!=nil { writeWritablePeriodLockError(w,err); return }
	var id string
	err=tx.QueryRowContext(r.Context(),`
		INSERT INTO operations.document_records(period_id,correspondence_id,title,category,description,created_by)
		VALUES($1::uuid,$2::uuid,$3,$4,$5,$6::uuid) RETURNING id::text
	`,scope.PeriodID,nullableString(request.CorrespondenceID),request.Title,request.Category,request.Description,event.ActorUserID).Scan(&id)
	if err!=nil { writeOperationsError(w,http.StatusBadRequest); return }
	event.EntityType="document"
	event.EntityID=id
	if err:=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err:=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusCreated,map[string]string{"id":id})
}

func (h *Handler) createDocumentVersion(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	documentID:=strings.TrimSpace(r.PathValue("documentID"))
	if !ok || scope.Type!=authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) || !validOperationsUUID(documentID) { writeOperationsError(w,http.StatusBadRequest); return }
	var request documentVersionRequest
	if !decodeDocumentJSON(w,r,&request) { return }
	request.FileName=strings.TrimSpace(request.FileName)
	request.MediaType=strings.TrimSpace(request.MediaType)
	request.MetadataNote=strings.TrimSpace(request.MetadataNote)
	if request.FileName=="" || len(request.FileName)>240 || request.MediaType=="" || len(request.MediaType)>120 || len(request.MetadataNote)>8000 {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	if request.ByteSize!=nil && (*request.ByteSize<0 || *request.ByteSize>10_000_000_000) { writeOperationsError(w,http.StatusBadRequest); return }
	if request.ChecksumSHA256!=nil {
		value:=strings.ToLower(strings.TrimSpace(*request.ChecksumSHA256))
		if value=="" { request.ChecksumSHA256=nil } else if !sha256Pattern.MatchString(value) { writeOperationsError(w,http.StatusBadRequest); return } else { request.ChecksumSHA256=&value }
	}
	event:=auditlog.EventFromContext(r.Context(),"secretariat.document_version.recorded",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable})
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	if err:=lockWritablePeriod(r.Context(),tx,scope.PeriodID); err!=nil { writeWritablePeriodLockError(w,err); return }
	var lockedDocumentID string
	if err:=tx.QueryRowContext(r.Context(),`SELECT id::text FROM operations.document_records WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE`,documentID,scope.PeriodID).Scan(&lockedDocumentID); err!=nil {
		if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound) } else { writeOperationsError(w,http.StatusServiceUnavailable) }
		return
	}
	var version int
	if err:=tx.QueryRowContext(r.Context(),`SELECT COALESCE(MAX(version_number),0)+1 FROM operations.document_versions WHERE document_id=$1::uuid`,documentID).Scan(&version); err!=nil {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	var id string
	if err:=tx.QueryRowContext(r.Context(),`
		INSERT INTO operations.document_versions(document_id,version_number,file_name,media_type,byte_size,checksum_sha256,metadata_note,recorded_by)
		VALUES($1::uuid,$2,$3,$4,$5,$6,$7,$8::uuid) RETURNING id::text
	`,documentID,version,request.FileName,request.MediaType,request.ByteSize,nullableString(request.ChecksumSHA256),request.MetadataNote,event.ActorUserID).Scan(&id); err!=nil {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	event.EntityType="document_version"
	event.EntityID=id
	if err:=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err:=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusCreated,map[string]any{"id":id,"version_number":version})
}

func (h *Handler) listDocumentVersions(w http.ResponseWriter,r *http.Request) {
	w.Header().Set("Cache-Control","no-store")
	scope,ok:=authz.ScopeFromContext(r.Context())
	documentID:=strings.TrimSpace(r.PathValue("documentID"))
	if !ok || scope.Type!=authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) || !validOperationsUUID(documentID) { writeOperationsError(w,http.StatusBadRequest); return }
	limit,offset,valid:=documentListPagination(r)
	if !valid { writeOperationsError(w,http.StatusBadRequest); return }
	rows,err:=h.db.QueryContext(r.Context(),`
		SELECT v.id::text,v.version_number,v.file_name,v.media_type,v.byte_size,v.checksum_sha256,v.metadata_note,
		       v.recorded_at::text,v.recorded_by::text
		FROM operations.document_versions v
		INNER JOIN operations.document_records d ON d.id=v.document_id
		WHERE d.id=$1::uuid AND d.period_id=$2::uuid
		ORDER BY v.version_number DESC,v.id DESC
		LIMIT $3 OFFSET $4
	`,documentID,scope.PeriodID,limit+1,offset)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer rows.Close()
	items:=make([]map[string]any,0,limit+1)
	for rows.Next() {
		var id,fileName,mediaType,note,recordedAt,recordedBy string
		var version int
		var byteSize sql.NullInt64
		var checksum sql.NullString
		if err:=rows.Scan(&id,&version,&fileName,&mediaType,&byteSize,&checksum,&note,&recordedAt,&recordedBy); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
		item:=map[string]any{"id":id,"version_number":version,"file_name":fileName,"media_type":mediaType,"metadata_note":note,"recorded_at":recordedAt,"recorded_by":recordedBy}
		if byteSize.Valid { item["byte_size"]=byteSize.Int64 }
		if checksum.Valid { item["checksum_sha256"]=checksum.String }
		items=append(items,item)
	}
	if err:=rows.Err(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	hasMore:=len(items)>limit
	if hasMore { items=items[:limit] }
	writeOperationsJSON(w,http.StatusOK,map[string]any{"items":items,"limit":limit,"offset":offset,"has_more":hasMore})
}

