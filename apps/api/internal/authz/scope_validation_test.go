package authz

import "testing"

func TestScopeValidateAcceptsOnlyWellFormedShapes(t *testing.T) {
	const periodID = "00000000-0000-4000-8000-000000000001"
	const divisionID = "00000000-0000-4000-8000-000000000002"
	const projectID = "00000000-0000-4000-8000-000000000003"

	tests := []struct {
		name  string
		scope Scope
		valid bool
	}{
		{name: "global", scope: Scope{Type: ScopeGlobal}, valid: true},
		{name: "period", scope: Scope{Type: ScopePeriod, PeriodID: periodID}, valid: true},
		{name: "division", scope: Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionID}, valid: true},
		{name: "project", scope: Scope{Type: ScopeProject, ProjectID: projectID}, valid: true},
		{name: "unknown type", scope: Scope{Type: ScopeType("unknown")}},
		{name: "global with period", scope: Scope{Type: ScopeGlobal, PeriodID: periodID}},
		{name: "period missing id", scope: Scope{Type: ScopePeriod}},
		{name: "period malformed id", scope: Scope{Type: ScopePeriod, PeriodID: "not-a-uuid"}},
		{name: "period with division", scope: Scope{Type: ScopePeriod, PeriodID: periodID, DivisionID: divisionID}},
		{name: "period with project", scope: Scope{Type: ScopePeriod, PeriodID: periodID, ProjectID: projectID}},
		{name: "division missing period", scope: Scope{Type: ScopeDivision, DivisionID: divisionID}},
		{name: "division missing division", scope: Scope{Type: ScopeDivision, PeriodID: periodID}},
		{name: "division malformed division", scope: Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: "bad"}},
		{name: "division with project", scope: Scope{Type: ScopeDivision, PeriodID: periodID, DivisionID: divisionID, ProjectID: projectID}},
		{name: "project missing id", scope: Scope{Type: ScopeProject}},
		{name: "project malformed id", scope: Scope{Type: ScopeProject, ProjectID: "bad"}},
		{name: "project with period", scope: Scope{Type: ScopeProject, ProjectID: projectID, PeriodID: periodID}},
		{name: "project with division", scope: Scope{Type: ScopeProject, ProjectID: projectID, DivisionID: divisionID}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.scope.Validate()
			if tt.valid && err != nil {
				t.Fatalf("Validate() error = %v, want nil", err)
			}
			if !tt.valid && err != ErrInvalidScope {
				t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidScope)
			}
		})
	}
}
