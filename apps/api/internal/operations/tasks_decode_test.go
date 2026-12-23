package operations

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)

func TestDecodeTaskRequestBoundaries(t *testing.T) {
 tests := []struct{name, body string; wantOK bool}{
  {"valid empty object", `{}`, true},
  {"unknown field", `{"unexpected":true}`, false},
  {"trailing JSON", `{} {}`, false},
  {"malformed JSON", `{"`, false},
  {"oversized body", `{"padding":"`+strings.Repeat("x", 64*1024)+`"}`, false},
 }
 for _, tc := range tests { t.Run(tc.name, func(t *testing.T) {
  req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
  rec := httptest.NewRecorder()
  var dst taskRequest
  got := decodeTaskRequest(rec, req, &dst)
  if got != tc.wantOK { t.Fatalf("decodeTaskRequest()=%v, want %v", got, tc.wantOK) }
  if !tc.wantOK && rec.Code != http.StatusBadRequest { t.Fatalf("status=%d, want 400", rec.Code) }
 }) }
}

func TestParseOptionalTimestamp(t *testing.T) {
 tests := []struct{name string; value *string; wantNil, wantErr bool}{
  {"nil", nil, true, false},
  {"blank", stringPointer("  "), true, false},
  {"valid RFC3339Nano", stringPointer("2026-12-23T10:11:12.123456789+07:00"), false, false},
  {"invalid", stringPointer("yesterday"), false, true},
 }
 for _, tc := range tests { t.Run(tc.name, func(t *testing.T) {
  got, err := parseOptionalTimestamp(tc.value)
  if (err != nil) != tc.wantErr { t.Fatalf("error=%v, wantErr=%v", err, tc.wantErr) }
  if tc.wantNil { if got != nil { t.Fatalf("value=%v, want nil", got) }; return }
  if tc.wantErr { return }
  parsed, ok := got.(time.Time)
  if !ok { t.Fatalf("value type=%T, want time.Time", got) }
  if parsed.Location() == nil { t.Fatal("parsed timestamp has nil location") }
 }) }
}

func stringPointer(value string) *string { return &value }