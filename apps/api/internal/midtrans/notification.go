package midtrans

import (
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"strings"
)

// NotificationSignatureInput contains only the fields used by Midtrans'
// documented HTTP notification signature formula.
type NotificationSignatureInput struct {
	OrderID      string
	StatusCode   string
	GrossAmount  string
	SignatureKey string
}

// VerifyNotificationSignature checks
// SHA512(order_id + status_code + gross_amount + SignatureSecretKey).
// The Signature Secret Key is intentionally separate from the Server Key used
// by Client.CreateTransaction.
func VerifyNotificationSignature(input NotificationSignatureInput, signatureSecretKey string) bool {
	if input.OrderID == "" || input.StatusCode == "" || input.GrossAmount == "" ||
		input.SignatureKey == "" || signatureSecretKey == "" {
		return false
	}
	provided, err := hex.DecodeString(strings.TrimSpace(input.SignatureKey))
	if err != nil || len(provided) != sha512.Size {
		return false
	}
	digest := sha512.Sum512([]byte(input.OrderID + input.StatusCode + input.GrossAmount + signatureSecretKey))
	return subtle.ConstantTimeCompare(provided, digest[:]) == 1
}
