package midtrans

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCreateTransactionUsesServerKeyAndReturnsSnapToken(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/snap/v1/transactions" {
			t.Errorf("request = %s %s, want POST /snap/v1/transactions", r.Method, r.URL.Path)
		}
		wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("server-secret:"))
		if got := r.Header.Get("Authorization"); got != wantAuth {
			t.Errorf("Authorization header mismatch")
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type=%q, want application/json", got)
		}
		var payload snapPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode Snap payload: %v", err)
		}
		if payload.TransactionDetails.OrderID != "oweb-dues-2026-001" ||
			payload.TransactionDetails.GrossAmount != 125000 || !payload.CreditCard.Secure {
			t.Errorf("unexpected transaction payload: %+v", payload)
		}
		if payload.CustomerDetails == nil || payload.CustomerDetails.Email != "member@example.test" {
			t.Errorf("customer details missing from payload")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"snap-token","redirect_url":"https://app.sandbox.midtrans.com/snap/v2/vtweb/token"}`))
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "server-secret", server.Client())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	response, err := client.CreateTransaction(context.Background(), SnapRequest{
		OrderID: "oweb-dues-2026-001", GrossAmount: 125000,
		CustomerDetails: &CustomerDetails{FirstName: "OWEB", Email: "member@example.test"},
	})
	if err != nil {
		t.Fatalf("CreateTransaction: %v", err)
	}
	if response.Token != "snap-token" || response.RedirectURL == "" {
		t.Fatalf("Snap response=%+v, want token and redirect URL", response)
	}
}

func TestCreateTransactionRejectsInvalidInputsAndProviderErrors(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "sensitive provider response", http.StatusBadRequest)
	}))
	defer server.Close()
	client, err := NewClient(server.URL, "server-secret", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []SnapRequest{
		{OrderID: "", GrossAmount: 100},
		{OrderID: "contains spaces", GrossAmount: 100},
		{OrderID: "valid-order", GrossAmount: 0},
		{OrderID: "valid-order", GrossAmount: -1},
		{OrderID: string(make([]byte, 51)), GrossAmount: 100},
	} {
		if _, err := client.CreateTransaction(context.Background(), input); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("input %+v error=%v, want ErrInvalidRequest", input, err)
		}
	}
	_, err = client.CreateTransaction(context.Background(), SnapRequest{OrderID: "valid-order", GrossAmount: 100})
	if !errors.Is(err, ErrProviderResponse) {
		t.Fatalf("provider error=%v, want ErrProviderResponse", err)
	}
	if strings.Contains(err.Error(), "sensitive provider response") {
		t.Fatal("provider response body must not be exposed")
	}
}

func TestNewClientRequiresExplicitHTTPSOrigin(t *testing.T) {
	for _, value := range []string{
		"", "http://example.test", "https://user:pass@example.test",
		"https://example.test/path", "https://example.test?key=value",
	} {
		if _, err := NewClient(value, "server-secret", nil); err == nil {
			t.Fatalf("NewClient(%q) unexpectedly succeeded", value)
		}
	}
	if _, err := NewClient("https://app.sandbox.midtrans.com", "server-secret", nil); err != nil {
		t.Fatalf("valid explicit sandbox origin rejected: %v", err)
	}
}

func TestValidRedirectURLAllowsOnlyMidtransSnapHostsAndPaths(t *testing.T) {
	accepted := []string{
		"https://app.sandbox.midtrans.com/snap/v2/vtweb/sandbox-token",
		"https://app.midtrans.com/snap/v2/vtweb/production-token?language=id",
		"https://app.sandbox.midtrans.com/snap/v3/redirection/sandbox-token",
		"https://app.midtrans.com/snap/v3/redirection/production-token?gopayMode=qr",
	}
	for _, value := range accepted {
		if !validRedirectURL(value) {
			t.Errorf("validRedirectURL(%q)=false, want true", value)
		}
	}
	rejected := []string{
		"", "http://app.sandbox.midtrans.com/snap/v2/vtweb/token",
		"https://evil.example/snap/v2/vtweb/token",
		"https://app.sandbox.midtrans.com.evil.example/snap/v2/vtweb/token",
		"https://user@app.sandbox.midtrans.com/snap/v2/vtweb/token",
		"https://app.sandbox.midtrans.com:8443/snap/v2/vtweb/token",
		"https://app.sandbox.midtrans.com/snap/v2/vtweb/",
		"https://app.sandbox.midtrans.com/snap/v1/vtweb/token",
		"https://app.sandbox.midtrans.com/snap/v2/other/token",
		"https://app.sandbox.midtrans.com/merchant/finish",
		"https://app.midtrans.com/snap/v3/redirection/token#fragment",
	}
	for _, value := range rejected {
		if validRedirectURL(value) {
			t.Errorf("validRedirectURL(%q)=true, want false", value)
		}
	}
}

func TestCreateTransactionRejectsUntrustedRedirectURL(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"snap-token","redirect_url":"https://evil.example/snap/v2/vtweb/token"}`))
	}))
	defer server.Close()
	client, err := NewClient(server.URL, "server-secret", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.CreateTransaction(context.Background(), SnapRequest{OrderID: "valid-order", GrossAmount: 100})
	if !errors.Is(err, ErrProviderResponse) {
		t.Fatalf("CreateTransaction error=%v, want ErrProviderResponse for untrusted redirect URL", err)
	}
}
