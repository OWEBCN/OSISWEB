package operations

import (
	"net/http/httptest"
	"testing"
)

func TestCashbookReadErrorsDisableCaching(t *testing.T) {
	tests := []struct {
		name string
		call func(*Handler, *httptest.ResponseRecorder)
	}{
		{
			name: "transaction list",
			call: func(h *Handler, recorder *httptest.ResponseRecorder) {
				h.listCashbookTransactions(recorder, httptest.NewRequest("GET", "/api/v1/finance/cashbook", nil))
			},
		},
		{
			name: "transaction event history",
			call: func(h *Handler, recorder *httptest.ResponseRecorder) {
				request := httptest.NewRequest("GET", "/api/v1/finance/cashbook/11111111-1111-4111-8111-111111111111/events", nil)
				request.SetPathValue("transactionID", "11111111-1111-4111-8111-111111111111")
				h.listCashbookTransactionEvents(recorder, request)
			},
		},
		{
			name: "aggregate report",
			call: func(h *Handler, recorder *httptest.ResponseRecorder) {
				h.getCashbookReport(recorder, httptest.NewRequest("GET", "/api/v1/finance/cashbook/report", nil))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			tt.call(&Handler{}, recorder)

			if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
				t.Fatalf("Content-Type = %q, want application/json; charset=utf-8", got)
			}
		})
	}
}
