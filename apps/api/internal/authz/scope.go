package authz

import (
	"errors"
	"fmt"
	"strings"
)

type ScopeType string

const (
	ScopeGlobal   ScopeType = "global"
	ScopePeriod   ScopeType = "period"
	ScopeDivision ScopeType = "division"
	ScopeProject  ScopeType = "project"
)

var (
	ErrInvalidScope = errors.New("authorization scope is invalid")
	ErrProjectScopeUnavailable = errors.New("project authorization scope is not available yet")
)

// Scope describes the resource context being accessed. Division scope includes
// both the division and its parent period to prevent cross-period ambiguity.
type Scope struct {
	Type       ScopeType
	PeriodID   string
	DivisionID string
	ProjectID  string
}

func (s Scope) Validate() error {
	switch s.Type {
	case ScopeGlobal:
		if s.PeriodID != "" || s.DivisionID != "" || s.ProjectID != "" {
			return ErrInvalidScope
		}
	case ScopePeriod:
		if !isUUIDLike(s.PeriodID) || s.DivisionID != "" || s.ProjectID != "" {
			return ErrInvalidScope
		}
	case ScopeDivision:
		if !isUUIDLike(s.PeriodID) || !isUUIDLike(s.DivisionID) || s.ProjectID != "" {
			return ErrInvalidScope
		}
	case ScopeProject:
		if !isUUIDLike(s.ProjectID) || s.PeriodID != "" || s.DivisionID != "" {
			return ErrInvalidScope
		}
		return ErrProjectScopeUnavailable
	default:
		return ErrInvalidScope
	}
	return nil
}

func isUUIDLike(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) != 36 {
		return false
	}
	for i, r := range value {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
				return false
			}
		}
	}
	return true
}

func (s Scope) String() string {
	switch s.Type {
	case ScopeGlobal:
		return "global"
	case ScopePeriod:
		return fmt.Sprintf("period:%s", s.PeriodID)
	case ScopeDivision:
		return fmt.Sprintf("division:%s:%s", s.PeriodID, s.DivisionID)
	case ScopeProject:
		return fmt.Sprintf("project:%s", s.ProjectID)
	default:
		return "invalid"
	}
}
