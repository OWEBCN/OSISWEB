package operations

import (
 "net/http/httptest"
 "testing"

 "github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

func TestProjectScopeRequiresValidUUID(t *testing.T) {
 h:=&Handler{}
 valid:="11111111-1111-4111-8111-111111111111"
 req:=httptest.NewRequest("GET","/",nil)
 req.SetPathValue("prokerID",valid)
 scope,err:=h.projectScope(req)
 if err!=nil { t.Fatalf("valid project UUID rejected: %v",err) }
 if scope.Type!=authz.ScopeProject || scope.ProjectID!=valid { t.Fatalf("scope=%+v, want project scope for %s",scope,valid) }

 for _, value:=range []string{
  "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "111111111111411181111111111111111111",
  "11111111-1111-4111-8111-11111111111z",
  "",
 } {
  t.Run(value,func(t *testing.T){
   request:=httptest.NewRequest("GET","/",nil)
   request.SetPathValue("prokerID",value)
   if _,err:=h.projectScope(request); err==nil { t.Fatalf("malformed project ID %q accepted",value) }
  })
 }
}