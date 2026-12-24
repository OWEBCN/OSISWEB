package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

func TestProkerChecklistListAndHistoryEnforceExactProjectScope(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	actorA := createOperationalReadScopeUser(t, db, "checklist_scope_actor_a", suffix)
	actorB := createOperationalReadScopeUser(t, db, "checklist_scope_actor_b", suffix)
	periodA := createPeriodLockFixture(t, db, "draft")
	periodB := createPeriodLockFixture(t, db, "draft")
	projectA := createProjectPeriodLockFixture(t, db, periodA)
	projectB := createProjectPeriodLockFixture(t, db, periodB)

	createChecklistItem := func(projectID, periodID, actorID, key, title string, required bool, status string) (string, string) {
		t.Helper()
		var itemID, eventID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.proker_checklist_items(
				proker_id,period_id,item_key,title,description,is_required,status,created_by
			) VALUES($1::uuid,$2::uuid,$3,$4,'Project-scoped checklist fixture',$5,$6,$7::uuid)
			RETURNING id::text
		`, projectID, periodID, key, title, required, status, actorID).Scan(&itemID); err != nil {
			t.Fatalf("create checklist item %s: %v", key, err)
		}
		after, err := json.Marshal(map[string]any{
			"item_key": key,
			"title": title,
			"is_required": required,
			"status": status,
		})
		if err != nil {
			t.Fatalf("marshal checklist event snapshot: %v", err)
		}
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.proker_checklist_events(
				checklist_item_id,actor_user_id,event_type,reason,after_state
			) VALUES($1::uuid,$2::uuid,'created','Project read-scope fixture',$3::jsonb)
			RETURNING id::text
		`, itemID, actorID, string(after)).Scan(&eventID); err != nil {
			t.Fatalf("create checklist history %s: %v", key, err)
		}
		return itemID, eventID
	}

	itemA, _ := createChecklistItem(projectA, periodA, actorA, "project-a-proof", "Project A checklist item", true, "accepted")
	itemB, _ := createChecklistItem(projectB, periodB, actorB, "project-b-private", "Project B unrelated checklist item", true, "not_started")

	assignOperationalReadPermission(t, db, "proker.checklist.read", "checkread", suffix,
		struct{ userID, periodID string }{actorA, periodA},
		struct{ userID, periodID string }{actorB, periodB},
	)
	for _, item := range []struct{ actorID, projectID string }{
		{actorA, projectA},
		{actorB, projectB},
	} {
		decision, err := authz.NewService(db).Authorize(ctx, item.actorID, "proker.checklist.read", authz.Scope{
			Type: authz.ScopeProject,
			ProjectID: item.projectID,
		})
		if err != nil || !decision.Allowed {
			t.Fatalf("checklist project read preflight denied: actor=%s project=%s decision=%+v err=%v", item.actorID, item.projectID, decision, err)
		}
	}

	listPathA := "/api/v1/operations/prokers/" + projectA + "/checklist"
	listPathB := "/api/v1/operations/prokers/" + projectB + "/checklist"
	authorized := operationalReadScopeRequest(t, db, actorA, true, http.MethodGet, listPathA)
	if authorized.Code != http.StatusOK {
		t.Fatalf("Project A checklist list status=%d body=%s, want 200", authorized.Code, authorized.Body.String())
	}
	if got := authorized.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("checklist list Cache-Control=%q, want no-store", got)
	}
	if got := authorized.Header().Get("Pragma"); got != "no-cache" {
		t.Fatalf("checklist list Pragma=%q, want no-cache", got)
	}
	var listPayload struct {
		Items []struct {
			ID string `json:"id"`
			ProkerID string `json:"proker_id"`
			PeriodID string `json:"period_id"`
			ItemKey string `json:"item_key"`
			Title string `json:"title"`
			Required bool `json:"is_required"`
			Status string `json:"status"`
		} `json:"items"`
		Summary struct {
			RequiredTotal int `json:"required_total"`
			RequiredAccepted int `json:"required_accepted"`
			RequiredComplete bool `json:"required_complete"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(authorized.Body.Bytes(), &listPayload); err != nil {
		t.Fatalf("decode Project A checklist list: %v", err)
	}
	if len(listPayload.Items) != 1 || listPayload.Items[0].ID != itemA ||
		listPayload.Items[0].ProkerID != projectA || listPayload.Items[0].PeriodID != periodA ||
		listPayload.Items[0].ItemKey != "project-a-proof" ||
		listPayload.Items[0].Title != "Project A checklist item" ||
		!listPayload.Items[0].Required || listPayload.Items[0].Status != "accepted" {
		t.Fatalf("Project A checklist contains foreign or unexpected records: %+v", listPayload.Items)
	}
	if listPayload.Summary.RequiredTotal != 1 || listPayload.Summary.RequiredAccepted != 1 || !listPayload.Summary.RequiredComplete {
		t.Fatalf("Project A checklist summary mismatch: %+v", listPayload.Summary)
	}
	if strings.Contains(authorized.Body.String(), itemB) || strings.Contains(authorized.Body.String(), "Project B unrelated checklist item") {
		t.Fatalf("Project A checklist disclosed Project B data: %s", authorized.Body.String())
	}

	unrelated := operationalReadScopeRequest(t, db, actorA, true, http.MethodGet, listPathB)
	if unrelated.Code != http.StatusForbidden {
		t.Fatalf("Project A actor reading Project B checklist status=%d body=%s, want 403", unrelated.Code, unrelated.Body.String())
	}
	if strings.Contains(unrelated.Body.String(), itemB) || strings.Contains(unrelated.Body.String(), "Project B unrelated checklist item") {
		t.Fatalf("unrelated-project checklist denial disclosed private data: %s", unrelated.Body.String())
	}
	if response := operationalReadScopeRequest(t, db, actorB, true, http.MethodGet, listPathB); response.Code != http.StatusOK {
		t.Fatalf("Project B exact-scope checklist status=%d body=%s, want 200", response.Code, response.Body.String())
	}
	if response := operationalReadScopeRequest(t, db, "", false, http.MethodGet, listPathA); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous checklist list status=%d body=%s, want 401", response.Code, response.Body.String())
	}

	historyPathA := "/api/v1/operations/prokers/" + projectA + "/checklist/" + itemA + "/history"
	history := operationalReadScopeRequest(t, db, actorA, true, http.MethodGet, historyPathA)
	if history.Code != http.StatusOK {
		t.Fatalf("Project A checklist history status=%d body=%s, want 200", history.Code, history.Body.String())
	}
	if got := history.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("checklist history Cache-Control=%q, want no-store", got)
	}
	if got := history.Header().Get("Pragma"); got != "no-cache" {
		t.Fatalf("checklist history Pragma=%q, want no-cache", got)
	}
	var historyPayload struct {
		Items []struct {
			ID string `json:"id"`
			ActorUserID string `json:"actor_user_id"`
			EventType string `json:"event_type"`
			AfterState json.RawMessage `json:"after_state"`
		} `json:"items"`
	}
	if err := json.Unmarshal(history.Body.Bytes(), &historyPayload); err != nil {
		t.Fatalf("decode Project A checklist history: %v", err)
	}
	if len(historyPayload.Items) != 1 || historyPayload.Items[0].ActorUserID != actorA || historyPayload.Items[0].EventType != "created" {
		t.Fatalf("Project A checklist history actor/event mismatch: %+v", historyPayload.Items)
	}
	var afterState map[string]any
	if err := json.Unmarshal(historyPayload.Items[0].AfterState, &afterState); err != nil {
		t.Fatalf("decode checklist history snapshot: %v", err)
	}
	if afterState["title"] != "Project A checklist item" || afterState["item_key"] != "project-a-proof" {
		t.Fatalf("Project A checklist history snapshot mismatch: %v", afterState)
	}

	substitutedHistory := operationalReadScopeRequest(t, db, actorA, true, http.MethodGet,
		"/api/v1/operations/prokers/"+projectA+"/checklist/"+itemB+"/history")
	if substitutedHistory.Code != http.StatusOK {
		t.Fatalf("cross-project checklist ID substitution status=%d body=%s, want empty 200", substitutedHistory.Code, substitutedHistory.Body.String())
	}
	var substitutedPayload struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(substitutedHistory.Body.Bytes(), &substitutedPayload); err != nil {
		t.Fatalf("decode cross-project checklist history response: %v", err)
	}
	if len(substitutedPayload.Items) != 0 ||
		strings.Contains(substitutedHistory.Body.String(), actorB) ||
		strings.Contains(substitutedHistory.Body.String(), "Project B unrelated checklist item") {
		t.Fatalf("cross-project checklist ID substitution disclosed history: %s", substitutedHistory.Body.String())
	}
	if response := operationalReadScopeRequest(t, db, actorB, true, http.MethodGet,
		"/api/v1/operations/prokers/"+projectB+"/checklist/"+itemB+"/history"); response.Code != http.StatusOK {
		t.Fatalf("Project B exact-scope checklist history status=%d body=%s, want 200", response.Code, response.Body.String())
	}
	if response := operationalReadScopeRequest(t, db, "", false, http.MethodGet, historyPathA); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous checklist history status=%d body=%s, want 401", response.Code, response.Body.String())
	}
}
