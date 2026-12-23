package member

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestOrganizationStructureReadIsActivePeriodScopedAndReadOnly(t *testing.T) {
	f := newMemberHTTPFixture(t)
	suffix := fmt.Sprintf("%08x", uint64(time.Now().UnixNano())&0xffffffff)
	var divisionID, positionID string
	if err := f.db.QueryRow(`
		INSERT INTO organization.divisions(period_id,division_code,name,description,status,sort_order)
		VALUES($1::uuid,$2,'Structure Test Division','Read-only catalog fixture','inactive',7)
		RETURNING id::text
	`, f.periodID,"structure_division_"+suffix).Scan(&divisionID); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`
		INSERT INTO organization.positions(period_id,position_code,name,description,status,sort_order)
		VALUES($1::uuid,$2,'Structure Test Position','Read-only position fixture','active',9)
		RETURNING id::text
	`, f.periodID,"structure_position_"+suffix).Scan(&positionID); err != nil {
		t.Fatal(err)
	}

	for _, actor := range []struct{name,userID string}{
		{"Ketua OSIS",f.ketuaID},
		{"Pembina",f.pembinaID},
	} {
		response := mutationRequest(t,f,actor.userID,http.MethodGet,"/api/v1/organization/structure","")
		if response.Code != http.StatusOK {
			t.Fatalf("%s structure status=%d body=%s, want 200",actor.name,response.Code,response.Body.String())
		}
		var result organizationStructureResponse
		if err := json.Unmarshal(response.Body.Bytes(),&result); err != nil { t.Fatal(err) }
		if result.PeriodID != f.periodID || len(result.Divisions)==0 || len(result.Positions)==0 {
			t.Fatalf("%s structure response missing active period catalog: %+v",actor.name,result)
		}
		foundDivision,foundPosition := false,false
		for _, item := range result.Divisions {
			if item.ID==divisionID && item.Status=="inactive" && item.SortOrder==7 { foundDivision=true }
		}
		for _, item := range result.Positions {
			if item.ID==positionID && item.Status=="active" && item.SortOrder==9 { foundPosition=true }
		}
		if !foundDivision || !foundPosition {
			t.Fatalf("%s catalog omitted status/metadata rows: %+v",actor.name,result)
		}
		if strings.Contains(response.Body.String(),"appointment") || strings.Contains(response.Body.String(),"member_number") {
			t.Fatalf("%s structure catalog leaked member assignment data: %s",actor.name,response.Body.String())
		}
	}

	for _, role := range []string{"sekretaris_bph", "ketua_psdm"} {
		userID := f.createRoleUser(t,role,"")
		denied := mutationRequest(t,f,userID,http.MethodGet,"/api/v1/organization/structure","")
		if denied.Code != http.StatusForbidden {
			t.Errorf("%s structure status=%d body=%s, want 403 without member.read",role,denied.Code,denied.Body.String())
		}
	}
}
