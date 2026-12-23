package operations

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestDecodeChecklistRequestBoundaries(t *testing.T) {
 tests:=[]struct{name,body string; wantOK bool}{
  {"valid object", `{"title":"Checklist"}`, true},
  {"unknown field", `{"title":"Checklist","unexpected":true}`, false},
  {"trailing JSON", `{"title":"Checklist"} {}`, false},
  {"malformed JSON", `{"title":`, false},
  {"oversized body", `{"title":"`+strings.Repeat("x",64*1024)+`"}`, false},
 }
 for _,tc:=range tests { t.Run(tc.name,func(t *testing.T){
  req:=httptest.NewRequest(http.MethodPost,"/",strings.NewReader(tc.body))
  rec:=httptest.NewRecorder()
  _,got:=decodeChecklistRequest(rec,req)
  if got!=tc.wantOK { t.Fatalf("decodeChecklistRequest()=%v, want %v",got,tc.wantOK) }
  if !tc.wantOK && rec.Code!=http.StatusBadRequest { t.Fatalf("status=%d, want 400",rec.Code) }
 }) }
}