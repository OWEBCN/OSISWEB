package authz

import (
	"errors"
	"testing"
)

func TestScopeValidation(t *testing.T) {
	valid := []Scope{
		{Type: ScopeGlobal},
		{Type: ScopePeriod, PeriodID: "00000000-0000-4000-8000-000000000001"},
		{Type: ScopeDivision, PeriodID: "00000000-0000-4000-8000-000000000001", DivisionID: "00000000-0000-4000-8000-000000000002"},
	}
	for _, scope := range valid {
		if err := scope.Validate(); err != nil {
			t.Errorf("Validate(%s) = %v, want nil", scope, err)
		}
	}

	invalid := []Scope{
		{Type: ScopeGlobal, PeriodID: "00000000-0000-4000-8000-000000000001"},
		{Type: ScopePeriod},
		{Type: ScopePeriod, PeriodID: "not-a-uuid"},
		{Type: ScopeDivision, PeriodID: "00000000-0000-4000-8000-000000000001"},
		{Type: ScopeDivision, PeriodID: "not-a-uuid", DivisionID: "00000000-0000-4000-8000-000000000002"},
		{Type: ScopeType("unknown")},
	}
	for _, scope := range invalid {
		if err := scope.Validate(); !errors.Is(err, ErrInvalidScope) {
			t.Errorf("Validate(%s) = %v, want ErrInvalidScope", scope, err)
		}
	}
}

func TestProjectScopeIsExplicitlyUnavailable(t *testing.T) {
	scope := Scope{Type: ScopeProject, ProjectID: "00000000-0000-4000-8000-000000000001"}
	if err := scope.Validate(); !errors.Is(err, ErrProjectScopeUnavailable) {
		t.Fatalf("Validate(project) = %v, want ErrProjectScopeUnavailable", err)
	}
}
