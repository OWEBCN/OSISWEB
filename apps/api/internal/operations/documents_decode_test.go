package operations

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestDecodeDocumentJSONBoundaries(t *testing.T) {
 tests := []struct{name, body string; wantOK bool}{
  {"valid object", `{"title":"document"}`, true},
  {"unknown field", `{"title":"document","unexpected":true}`, false},
  {"trailing JSON", `{"title":"document"} null`, false},
  {"malformed JSON", `{"title":`, false},
  {"oversized body", `{"title":"`+strings.Repeat("x", 16*1024)+`"}`, false},
 }
 for _, tc := range tests { t.Run(tc.name, func(t *testing.T) {
  req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
  rec := httptest.NewRecorder()
  var dst struct { Title string `json:"title"` }
  got := decodeDocumentJSON(rec, req, &dst)
  if got != tc.wantOK { t.Fatalf("decodeDocumentJSON()=%v, want %v", got, tc.wantOK) }
  if !tc.wantOK && rec.Code != http.StatusBadRequest { t.Fatalf("status=%d, want 400", rec.Code) }
  if tc.wantOK && dst.Title != "document" { t.Fatalf("decoded title=%q", dst.Title) }
 }) }
}