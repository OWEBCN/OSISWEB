package operations

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestDecodeBudgetJSONBoundaries(t *testing.T) {
 tests := []struct{name, body string; wantOK bool}{
  {"valid object", `{"title":"budget"}`, true},
  {"unknown field", `{"title":"budget","unexpected":true}`, false},
  {"trailing JSON", `{"title":"budget"} {}`, false},
  {"malformed JSON", `{"title":`, false},
  {"oversized body", `{"title":"`+strings.Repeat("x", 24*1024)+`"}`, false},
 }
 for _, tc := range tests { t.Run(tc.name, func(t *testing.T) {
  req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
  rec := httptest.NewRecorder()
  var dst struct {
    Title string `json:"title"`
    Metadata map[string]any `json:"metadata"`
  }
  got := decodeBudgetJSON(rec, req, &dst)
  if got != tc.wantOK { t.Fatalf("decodeBudgetJSON()=%v, want %v", got, tc.wantOK) }
  if !tc.wantOK && rec.Code != http.StatusBadRequest { t.Fatalf("status=%d, want 400", rec.Code) }
  if tc.wantOK && dst.Title != "budget" { t.Fatalf("decoded title=%q", dst.Title) }
 }) }
}