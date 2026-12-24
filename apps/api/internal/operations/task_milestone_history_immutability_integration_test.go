package operations

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestTaskAndMilestoneHistoryRejectMutationAndDependencyRemovalIsOneWay(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "operations_history_actor_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create history actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	projectID := createProjectPeriodLockFixture(t, db, periodID)

	var taskID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.tasks(proker_id,period_id,title,description,created_by)
		VALUES($1::uuid,$2::uuid,'Immutable task history fixture','',$3::uuid)
		RETURNING id::text
	`, projectID, periodID, actorID).Scan(&taskID); err != nil {
		t.Fatalf("create task history fixture: %v", err)
	}
	var taskEventID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.task_events(task_id,actor_user_id,event_type,note,after_state)
		VALUES($1::uuid,$2::uuid,'created','original task event',$3::jsonb)
		RETURNING id::text
	`, taskID, actorID, `{"title":"Original task"}`).Scan(&taskEventID); err != nil {
		t.Fatalf("create task event: %v", err)
	}

	createMilestone := func(title string) string {
		t.Helper()
		var id string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO operations.proker_milestones(proker_id,title,created_by)
			VALUES($1::uuid,$2,$3::uuid)
			RETURNING id::text
		`, projectID, title, actorID).Scan(&id); err != nil {
			t.Fatalf("create milestone %s: %v", title, err)
		}
		return id
	}
	sourceMilestoneID := createMilestone("Immutable history source milestone")
	targetMilestoneID := createMilestone("Immutable history target milestone")
	replacementMilestoneID := createMilestone("Immutable history replacement milestone")

	var milestoneEventID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.milestone_events(milestone_id,actor_user_id,event_type,after_state)
		VALUES($1::uuid,$2::uuid,'created',$3::jsonb)
		RETURNING id::text
	`, sourceMilestoneID, actorID, `{"title":"Original milestone"}`).Scan(&milestoneEventID); err != nil {
		t.Fatalf("create milestone event: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO operations.milestone_dependencies(milestone_id,depends_on_milestone_id,proker_id,created_by)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid)
	`, targetMilestoneID, sourceMilestoneID, projectID, actorID); err != nil {
		t.Fatalf("create milestone dependency: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		UPDATE operations.task_events SET note='tampered task event' WHERE id=$1::uuid
	`, taskEventID); err == nil {
		t.Fatal("task event UPDATE unexpectedly succeeded")
	}
	if _, err := db.ExecContext(ctx, `
		DELETE FROM operations.task_events WHERE id=$1::uuid
	`, taskEventID); err == nil {
		t.Fatal("task event DELETE unexpectedly succeeded")
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE operations.milestone_events SET after_state='{"title":"tampered milestone"}'::jsonb WHERE id=$1::uuid
	`, milestoneEventID); err == nil {
		t.Fatal("milestone event UPDATE unexpectedly succeeded")
	}
	if _, err := db.ExecContext(ctx, `
		DELETE FROM operations.milestone_events WHERE id=$1::uuid
	`, milestoneEventID); err == nil {
		t.Fatal("milestone event DELETE unexpectedly succeeded")
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE operations.milestone_dependencies
		SET depends_on_milestone_id=$3::uuid
		WHERE milestone_id=$1::uuid AND depends_on_milestone_id=$2::uuid
	`, targetMilestoneID, sourceMilestoneID, replacementMilestoneID); err == nil {
		t.Fatal("milestone dependency endpoint rewrite unexpectedly succeeded")
	}
	if _, err := db.ExecContext(ctx, `
		DELETE FROM operations.milestone_dependencies
		WHERE milestone_id=$1::uuid AND depends_on_milestone_id=$2::uuid
	`, targetMilestoneID, sourceMilestoneID); err == nil {
		t.Fatal("milestone dependency DELETE unexpectedly succeeded")
	}

	var taskEventCount, milestoneEventCount int
	var taskNote, taskTitle, milestoneTitle string
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*),MIN(note),MIN(after_state->>'title')
		FROM operations.task_events WHERE id=$1::uuid
	`, taskEventID).Scan(&taskEventCount, &taskNote, &taskTitle); err != nil {
		t.Fatalf("verify task event preservation: %v", err)
	}
	if taskEventCount != 1 || taskNote != "original task event" || taskTitle != "Original task" {
		t.Fatalf("task event changed after rejected mutation: count=%d note=%q title=%q", taskEventCount, taskNote, taskTitle)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*),MIN(after_state->>'title')
		FROM operations.milestone_events WHERE id=$1::uuid
	`, milestoneEventID).Scan(&milestoneEventCount, &milestoneTitle); err != nil {
		t.Fatalf("verify milestone event preservation: %v", err)
	}
	if milestoneEventCount != 1 || milestoneTitle != "Original milestone" {
		t.Fatalf("milestone event changed after rejected mutation: count=%d title=%q", milestoneEventCount, milestoneTitle)
	}

	if _, err := db.ExecContext(ctx, `
		UPDATE operations.milestone_dependencies
		SET removed_at=clock_timestamp(),removed_by=$3::uuid
		WHERE milestone_id=$1::uuid AND depends_on_milestone_id=$2::uuid
	`, targetMilestoneID, sourceMilestoneID, actorID); err != nil {
		t.Fatalf("perform first dependency retirement: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE operations.milestone_dependencies
		SET removed_at=clock_timestamp()+INTERVAL '1 second',removed_by=$3::uuid
		WHERE milestone_id=$1::uuid AND depends_on_milestone_id=$2::uuid
	`, targetMilestoneID, sourceMilestoneID, actorID); err == nil {
		t.Fatal("milestone dependency retirement was repeated")
	}
	var persistedTarget, persistedCreator string
	var removedAtPresent bool
	if err := db.QueryRowContext(ctx, `
		SELECT depends_on_milestone_id::text,created_by::text,removed_at IS NOT NULL
		FROM operations.milestone_dependencies
		WHERE milestone_id=$1::uuid AND depends_on_milestone_id=$2::uuid
	`, targetMilestoneID, sourceMilestoneID).Scan(&persistedTarget, &persistedCreator, &removedAtPresent); err != nil {
		t.Fatalf("read retained milestone dependency: %v", err)
	}
	if persistedTarget != sourceMilestoneID || persistedCreator != actorID || !removedAtPresent {
		t.Fatalf("dependency history changed unexpectedly: target=%s creator=%s removed=%v", persistedTarget, persistedCreator, removedAtPresent)
	}
}
