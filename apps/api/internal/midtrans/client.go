package midtrans

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	ErrInvalidRequest   = errors.New("invalid Midtrans Snap request")
	ErrProviderResponse = errors.New("invalid Midtrans Snap provider response")
)

const maxProviderResponseBytes = 1 << 20

// Client creates server-side Midtrans Snap transactions. It deliberately
// requires an explicit environment URL and never exposes the Server Key.
type Client struct {
	baseURL    string
	serverKey  string
	httpClient *http.Client
}

type CustomerDetails struct {
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	Email     string `json:"email,omitempty"`
	Phone     string `json:"phone,omitempty"`
}

type SnapRequest struct {
	OrderID         string
	GrossAmount     int64
	CustomerDetails *CustomerDetails
}

type SnapResponse struct {
	Token       string `json:"token"`
	RedirectURL string `json:"redirect_url"`
}

type snapPayload struct {
	TransactionDetails struct {
		OrderID     string `json:"order_id"`
		GrossAmount int64  `json:"gross_amount"`
	} `json:"transaction_details"`
	CreditCard struct {
		Secure bool `json:"secure"`
	} `json:"credit_card"`
	CustomerDetails *CustomerDetails `json:"customer_details,omitempty"`
}

func NewClient(baseURL, serverKey string, httpClient *http.Client) (*Client, error) {
	baseURL = strings.TrimSpace(baseURL)
	serverKey = strings.TrimSpace(serverKey)
	if baseURL == "" || serverKey == "" {
		return nil, errors.New("Midtrans base URL and Server Key are required")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Path != "" && parsed.Path != "/") {
		return nil, errors.New("Midtrans base URL must be an HTTPS origin without credentials, path, query, or fragment")
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		baseURL: strings.TrimRight(parsed.String(), "/"),
		serverKey: serverKey,
		httpClient: httpClient,
	}, nil
}

func validOrderID(value string) bool {
	if value == "" || len(value) > 50 {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') || char == '-' || char == '_' ||
			char == '~' || char == '.' {
			continue
		}
		return false
	}
	return true
}

func validRedirectURL(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" ||
		parsed.User != nil || parsed.Fragment != "" || parsed.Port() != "" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "app.sandbox.midtrans.com" && host != "app.midtrans.com" {
		return false
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 4 || parts[0] != "snap" || parts[3] == "" {
		return false
	}
	return (parts[1] == "v2" && parts[2] == "vtweb") ||
		(parts[1] == "v3" && parts[2] == "redirection")
}

func (c *Client) CreateTransaction(ctx context.Context, input SnapRequest) (SnapResponse, error) {
	if c == nil || c.httpClient == nil || c.serverKey == "" ||
		!validOrderID(input.OrderID) || input.GrossAmount <= 0 {
		return SnapResponse{}, ErrInvalidRequest
	}

	payload := snapPayload{
		CustomerDetails: input.CustomerDetails,
	}
	payload.TransactionDetails.OrderID = input.OrderID
	payload.TransactionDetails.GrossAmount = input.GrossAmount
	payload.CreditCard.Secure = true
	body, err := json.Marshal(payload)
	if err != nil {
		return SnapResponse{}, fmt.Errorf("%w: encode request", ErrInvalidRequest)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.baseURL+"/snap/v1/transactions", bytes.NewReader(body))
	if err != nil {
		return SnapResponse{}, fmt.Errorf("%w: build request", ErrInvalidRequest)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.serverKey+":")))

	response, err := c.httpClient.Do(request)
	if err != nil {
		return SnapResponse{}, fmt.Errorf("Midtrans Snap request failed: %w", err)
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxProviderResponseBytes+1))
	if err != nil || len(responseBody) > maxProviderResponseBytes {
		return SnapResponse{}, ErrProviderResponse
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		// Do not echo provider response bodies: they may contain sensitive data.
		return SnapResponse{}, fmt.Errorf("%w: HTTP %d", ErrProviderResponse, response.StatusCode)
	}
	var result SnapResponse
	if err := json.Unmarshal(responseBody, &result); err != nil ||
		strings.TrimSpace(result.Token) == "" || !validRedirectURL(result.RedirectURL) {
		return SnapResponse{}, ErrProviderResponse
	}
	return result, nil
}
