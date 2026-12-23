package operations

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestDecodeCommitteeJSONBoundaries(t *testing.T) {
 tests := []struct{name, body string; wantOK bool}{
  {"valid object", `{"name":"committee"}`, true},
  {"unknown field", `{"name":"committee","unexpected":true}`, false},
  {"trailing JSON", `{"name":"committee"} {"name":"second"}`, false},
  {"malformed JSON", `{"name":`, false},
  {"oversized body", `{"name":"`+strings.Repeat("x", 64*1024)+`"}`, false},
 }
 for _, tc := range tests { t.Run(tc.name, func(t *testing.T) {
  req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
  rec := httptest.NewRecorder()
  var dst struct { Name string `json:"name"` }
  got := decodeCommitteeJSON(rec, req, &dst)
  if got != tc.wantOK { t.Fatalf("decodeCommitteeJSON()=%v, want %v", got, tc.wantOK) }
  if !tc.wantOK && rec.Code != http.StatusBadRequest { t.Fatalf("status=%d, want 400", rec.Code) }
  if tc.wantOK && dst.Name != "committee" { t.Fatalf("decoded name=%q", dst.Name) }
 }) }
}