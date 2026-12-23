package operations

import (
 "net/http/httptest"
 "testing"

 "github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

func TestBudgetPeriodScopeValidation(t *testing.T) {
 h:=&Handler{}
 valid:="11111111-1111-4111-8111-111111111111"
 req:=httptest.NewRequest("GET","/",nil)
 req.SetPathValue("periodID",valid)
 scope,err:=h.budgetPeriodScope(req)
 if err!=nil { t.Fatalf("valid period UUID rejected: %v",err) }
 if scope.Type!=authz.ScopePeriod || scope.PeriodID!=valid { t.Fatalf("scope=%+v, want exact period scope",scope) }

 for _, value:=range []string{"", "bad", "11111111-1111-4111-8111-11111111111z", "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"} {
  t.Run(value,func(t *testing.T){
   request:=httptest.NewRequest("GET","/",nil)
   request.SetPathValue("periodID",value)
   if _,err:=h.budgetPeriodScope(request); err==nil { t.Fatalf("invalid period ID %q accepted",value) }
  })
 }
}