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

type checklistTemplateItem struct {
	ID string `json:"id"`
	ItemKey string `json:"item_key"`
	Title string `json:"title"`
	Description string `json:"description"`
	Required bool `json:"is_required"`
	DueOffsetDays *int `json:"due_offset_days"`
	SortOrder int `json:"sort_order"`
}

type checklistTemplate struct {
	ID string `json:"id"`
	PeriodID string `json:"period_id"`
	Key string `json:"template_key"`
	Version int `json:"version_number"`
	Name string `json:"name"`
	Description string `json:"description"`
	Status string `json:"status"`
	CreatedAt string `json:"created_at"`
	PublishedAt *string `json:"published_at"`
	Items []checklistTemplateItem `json:"items"`
}

type checklistTemplateDraftRequest struct {
	Key string `json:"template_key"`
	Name string `json:"name"`
	Description string `json:"description"`
}

type checklistTemplateItemRequest struct {
	ItemKey string `json:"item_key"`
	Title string `json:"title"`
	Description string `json:"description"`
	Required bool `json:"is_required"`
	DueOffsetDays *int `json:"due_offset_days"`
	SortOrder int `json:"sort_order"`
}

func decodeTemplateJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return false
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeOperationsError(w, http.StatusBadRequest)
		return false
	}
	return true
}

func (h *Handler) checklistTemplatePeriodScope(r *http.Request) (authz.Scope, error) {
	periodID := strings.TrimSpace(r.PathValue("periodID"))
	if !validOperationsUUID(periodID) {
		return authz.Scope{}, errors.New("invalid period id")
	}
	var exists bool
	if err := h.db.QueryRowContext(r.Context(),
		"SELECT EXISTS(SELECT 1 FROM organization.periods WHERE id=$1::uuid)", periodID).Scan(&exists); err != nil {
		return authz.Scope{}, err
	}
	if !exists {
		return authz.Scope{}, sql.ErrNoRows
	}
	return authz.Scope{Type: authz.ScopePeriod, PeriodID: periodID}, nil
}

func (h *Handler) listChecklistTemplates(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT t.id::text,t.period_id::text,t.template_key,t.version_number,t.name,t.description,t.status,
		       to_char(t.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       to_char(t.published_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       i.id::text,i.item_key,i.title,i.description,i.is_required,i.due_offset_days,i.sort_order
		FROM operations.proker_checklist_templates t
		LEFT JOIN operations.proker_checklist_template_items i ON i.template_id=t.id
		WHERE t.period_id=$1::uuid
		ORDER BY t.template_key,t.version_number DESC,i.sort_order,i.item_key
	`, scope.PeriodID)
	if err != nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer rows.Close()
	templates := make([]checklistTemplate,0)
	index := map[string]int{}
	for rows.Next() {
		var t checklistTemplate
		var published sql.NullString
		var itemID,itemKey,itemTitle,itemDescription sql.NullString
		var required sql.NullBool
		var dueOffset sql.NullInt64
		var sortOrder sql.NullInt64
		if err := rows.Scan(&t.ID,&t.PeriodID,&t.Key,&t.Version,&t.Name,&t.Description,&t.Status,
			&t.CreatedAt,&published,&itemID,&itemKey,&itemTitle,&itemDescription,&required,&dueOffset,&sortOrder); err != nil {
			writeOperationsError(w,http.StatusServiceUnavailable); return
		}
		if published.Valid { t.PublishedAt=&published.String }
		position, found := index[t.ID]
		if !found {
			t.Items=make([]checklistTemplateItem,0)
			position=len(templates)
			index[t.ID]=position
			templates=append(templates,t)
		}
		if itemID.Valid {
			item:=checklistTemplateItem{ID:itemID.String,ItemKey:itemKey.String,Title:itemTitle.String,
				Description:itemDescription.String,Required:required.Bool,SortOrder:int(sortOrder.Int64)}
			if dueOffset.Valid { value:=int(dueOffset.Int64); item.DueOffsetDays=&value }
			templates[position].Items=append(templates[position].Items,item)
		}
	}
	if err:=rows.Err(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusOK,map[string]any{"items":templates})
}

func (h *Handler) createChecklistTemplate(w http.ResponseWriter, r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	if !ok || scope.Type!=authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	var request checklistTemplateDraftRequest
	if !decodeTemplateJSON(w,r,&request) { return }
	request.Key=strings.TrimSpace(request.Key); request.Name=strings.TrimSpace(request.Name)
	request.Description=strings.TrimSpace(request.Description)
	if request.Key=="" || len(request.Key)>64 || request.Name=="" || len(request.Name)>180 || len(request.Description)>4000 {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	event:=auditlog.EventFromContext(r.Context(),"operations.proker_checklist_template.created",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	if err = lockChecklistPeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeChecklistPeriodLockError(w, err)
		return
	}

	var item checklistTemplate
	err=tx.QueryRowContext(r.Context(),`
		INSERT INTO operations.proker_checklist_templates(period_id,template_key,version_number,name,description,status,created_by)
		VALUES($1::uuid,$2,1,$3,$4,'draft',$5::uuid)
		RETURNING id::text,period_id::text,template_key,version_number,name,description,status,
		  to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`,scope.PeriodID,request.Key,request.Name,request.Description,event.ActorUserID).
		Scan(&item.ID,&item.PeriodID,&item.Key,&item.Version,&item.Name,&item.Description,&item.Status,&item.CreatedAt)
	if err!=nil {
		if strings.Contains(strings.ToLower(err.Error()),"unique") { writeOperationsError(w,http.StatusConflict) } else { writeOperationsError(w,http.StatusServiceUnavailable) }
		return
	}
	event.EntityType="proker_checklist_template"; event.EntityID=item.ID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err = tx.Commit(); err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	item.Items=make([]checklistTemplateItem,0)
	writeOperationsJSON(w,http.StatusCreated,item)
}

func (h *Handler) addChecklistTemplateItem(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	templateID:=strings.TrimSpace(r.PathValue("templateID"))
	if !ok || scope.Type!=authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) || !validOperationsUUID(templateID) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	var request checklistTemplateItemRequest
	if !decodeTemplateJSON(w,r,&request) { return }
	request.ItemKey=strings.TrimSpace(request.ItemKey); request.Title=strings.TrimSpace(request.Title)
	request.Description=strings.TrimSpace(request.Description)
	if request.ItemKey=="" || len(request.ItemKey)>64 || request.Title=="" || len(request.Title)>180 ||
		len(request.Description)>10000 || request.SortOrder<0 || request.SortOrder>1000000 ||
		(request.DueOffsetDays!=nil && (*request.DueOffsetDays<0 || *request.DueOffsetDays>3650)) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	event:=auditlog.EventFromContext(r.Context(),"operations.proker_checklist_template.item_created",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	if err = lockChecklistPeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeChecklistPeriodLockError(w, err)
		return
	}

	var status string
	if err = tx.QueryRowContext(r.Context(), `SELECT status FROM operations.proker_checklist_templates WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE`, templateID, scope.PeriodID).Scan(&status); err != nil { writeOperationsError(w, http.StatusConflict); return }
	if status != "draft" { writeOperationsError(w, http.StatusConflict); return }
	var item checklistTemplateItem
	err=tx.QueryRowContext(r.Context(),`
		INSERT INTO operations.proker_checklist_template_items(template_id,period_id,item_key,title,description,is_required,due_offset_days,sort_order)
		SELECT t.id,t.period_id,$3,$4,$5,$6,$7,$8
		FROM operations.proker_checklist_templates t
		WHERE t.id=$1::uuid AND t.period_id=$2::uuid AND t.status='draft'
		RETURNING id::text,item_key,title,description,is_required,due_offset_days,sort_order
	`,templateID,scope.PeriodID,request.ItemKey,request.Title,request.Description,request.Required,request.DueOffsetDays,request.SortOrder).
		Scan(&item.ID,&item.ItemKey,&item.Title,&item.Description,&item.Required,&item.DueOffsetDays,&item.SortOrder)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusConflict); return }
	if err!=nil {
		if strings.Contains(strings.ToLower(err.Error()),"unique") { writeOperationsError(w,http.StatusConflict) } else { writeOperationsError(w,http.StatusServiceUnavailable) }
		return
	}
	event.EntityType="proker_checklist_template_item"; event.EntityID=item.ID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err = tx.Commit(); err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusCreated,item)
}

func (h *Handler) updateChecklistTemplateItem(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	templateID:=strings.TrimSpace(r.PathValue("templateID")); itemID:=strings.TrimSpace(r.PathValue("itemID"))
	if !ok || scope.Type!=authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) || !validOperationsUUID(templateID) || !validOperationsUUID(itemID) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	var request checklistTemplateItemRequest
	if !decodeTemplateJSON(w,r,&request) { return }
	request.ItemKey=strings.TrimSpace(request.ItemKey); request.Title=strings.TrimSpace(request.Title)
	request.Description=strings.TrimSpace(request.Description)
	if request.ItemKey=="" || len(request.ItemKey)>64 || request.Title=="" || len(request.Title)>180 ||
		len(request.Description)>10000 || request.SortOrder<0 || request.SortOrder>1000000 ||
		(request.DueOffsetDays!=nil && (*request.DueOffsetDays<0 || *request.DueOffsetDays>3650)) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	event:=auditlog.EventFromContext(r.Context(),"operations.proker_checklist_template.item_updated",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	if err = lockChecklistPeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeChecklistPeriodLockError(w, err)
		return
	}

	var status string
	if err = tx.QueryRowContext(r.Context(), `SELECT status FROM operations.proker_checklist_templates WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE`, templateID, scope.PeriodID).Scan(&status); err != nil { writeOperationsError(w, http.StatusConflict); return }
	if status != "draft" { writeOperationsError(w, http.StatusConflict); return }
	var item checklistTemplateItem
	err=tx.QueryRowContext(r.Context(),`
		UPDATE operations.proker_checklist_template_items i
		SET item_key=$4,title=$5,description=$6,is_required=$7,due_offset_days=$8,sort_order=$9
		FROM operations.proker_checklist_templates t
		WHERE i.id=$1::uuid AND i.template_id=$2::uuid AND i.period_id=$3::uuid
		  AND t.id=i.template_id AND t.status='draft'
		RETURNING i.id::text,i.item_key,i.title,i.description,i.is_required,i.due_offset_days,i.sort_order
	`,itemID,templateID,scope.PeriodID,request.ItemKey,request.Title,request.Description,request.Required,request.DueOffsetDays,request.SortOrder).
		Scan(&item.ID,&item.ItemKey,&item.Title,&item.Description,&item.Required,&item.DueOffsetDays,&item.SortOrder)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusConflict); return }
	if err!=nil {
		if strings.Contains(strings.ToLower(err.Error()),"unique") { writeOperationsError(w,http.StatusConflict) } else { writeOperationsError(w,http.StatusServiceUnavailable) }
		return
	}
	event.EntityType="proker_checklist_template_item"; event.EntityID=item.ID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err = tx.Commit(); err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusOK,item)
}

func (h *Handler) publishChecklistTemplate(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	templateID:=strings.TrimSpace(r.PathValue("templateID"))
	if !ok || scope.Type!=authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) || !validOperationsUUID(templateID) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	event:=auditlog.EventFromContext(r.Context(),"operations.proker_checklist_template.published",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable})
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	if err = lockChecklistPeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeChecklistPeriodLockError(w, err)
		return
	}
	var key string
	var status string
	var version int
	err=tx.QueryRowContext(r.Context(),`
		SELECT template_key,status,version_number FROM operations.proker_checklist_templates
		WHERE id=$1::uuid AND period_id=$2::uuid FOR UPDATE
	`,templateID,scope.PeriodID).Scan(&key,&status,&version)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if status!="draft" { writeOperationsError(w,http.StatusConflict); return }
	var latestVersion int
	if err=tx.QueryRowContext(r.Context(),`
		SELECT MAX(version_number) FROM operations.proker_checklist_templates
		WHERE period_id=$1::uuid AND template_key=$2
	`,scope.PeriodID,key).Scan(&latestVersion); err!=nil {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	if version!=latestVersion { writeOperationsError(w,http.StatusConflict); return }
	var itemCount int
	if err=tx.QueryRowContext(r.Context(),`SELECT count(*) FROM operations.proker_checklist_template_items WHERE template_id=$1::uuid`,templateID).Scan(&itemCount); err!=nil {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	if itemCount==0 { writeOperationsError(w,http.StatusBadRequest); return }
	if _,err=tx.ExecContext(r.Context(),`
		UPDATE operations.proker_checklist_templates SET status='retired'
		WHERE period_id=$1::uuid AND template_key=$2 AND status='published'
	`,scope.PeriodID,key); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	var publishedAt string
	err=tx.QueryRowContext(r.Context(),`
		UPDATE operations.proker_checklist_templates SET status='published',published_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid AND period_id=$2::uuid AND status='draft'
		RETURNING to_char(published_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	`,templateID,scope.PeriodID).Scan(&publishedAt)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	event.EntityType="proker_checklist_template"; event.EntityID=templateID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusOK,map[string]any{"template_id":templateID,"status":"published","published_at":publishedAt})
}

func (h *Handler) createChecklistTemplateVersion(w http.ResponseWriter,r *http.Request) {
	scope,ok:=authz.ScopeFromContext(r.Context())
	sourceID:=strings.TrimSpace(r.PathValue("templateID"))
	if !ok || scope.Type!=authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) || !validOperationsUUID(sourceID) {
		writeOperationsError(w,http.StatusBadRequest); return
	}
	event:=auditlog.EventFromContext(r.Context(),"operations.proker_checklist_template.version_created",auditlog.OutcomeSuccess)
	if event.ActorType!=auditlog.ActorUser || !validOperationsUUID(event.ActorUserID) { writeOperationsError(w,http.StatusUnauthorized); return }
	tx,err:=h.db.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable})
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	defer tx.Rollback()
	if err = lockChecklistPeriod(r.Context(), tx, scope.PeriodID); err != nil {
		writeChecklistPeriodLockError(w, err)
		return
	}
	var key,name,description string
	err=tx.QueryRowContext(r.Context(),`
		SELECT template_key,name,description FROM operations.proker_checklist_templates
		WHERE id=$1::uuid AND period_id=$2::uuid AND status IN ('published','retired') FOR SHARE
	`,sourceID,scope.PeriodID).Scan(&key,&name,&description)
	if errors.Is(err,sql.ErrNoRows) { writeOperationsError(w,http.StatusNotFound); return }
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	var version int
	if err=tx.QueryRowContext(r.Context(),`SELECT COALESCE(MAX(version_number),0)+1 FROM operations.proker_checklist_templates WHERE period_id=$1::uuid AND template_key=$2`,scope.PeriodID,key).Scan(&version); err!=nil {
		writeOperationsError(w,http.StatusServiceUnavailable); return
	}
	var newID string
	err=tx.QueryRowContext(r.Context(),`
		INSERT INTO operations.proker_checklist_templates(period_id,template_key,version_number,name,description,status,created_by)
		VALUES($1::uuid,$2,$3,$4,$5,'draft',$6::uuid) RETURNING id::text
	`,scope.PeriodID,key,version,name,description,event.ActorUserID).Scan(&newID)
	if err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if _,err=tx.ExecContext(r.Context(),`
		INSERT INTO operations.proker_checklist_template_items(template_id,period_id,item_key,title,description,is_required,due_offset_days,sort_order)
		SELECT $1::uuid,period_id,item_key,title,description,is_required,due_offset_days,sort_order
		FROM operations.proker_checklist_template_items WHERE template_id=$2::uuid
	`,newID,sourceID); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	event.EntityType="proker_checklist_template"; event.EntityID=newID
	if err=auditlog.NewWriter(tx).Write(r.Context(),event); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	if err=tx.Commit(); err!=nil { writeOperationsError(w,http.StatusServiceUnavailable); return }
	writeOperationsJSON(w,http.StatusCreated,map[string]any{"id":newID,"period_id":scope.PeriodID,"template_key":key,"version_number":version,"status":"draft","name":name,"description":description})
}
