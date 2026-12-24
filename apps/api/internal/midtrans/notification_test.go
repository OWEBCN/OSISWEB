package midtrans

import (
	"crypto/sha512"
	"encoding/hex"
	"testing"
)

func TestVerifyNotificationSignatureUsesSeparateSignatureSecretKey(t *testing.T) {
	const secret = "signature-secret"
	digest := sha512.Sum512([]byte("order-1" + "200" + "100000.00" + secret))
	input := NotificationSignatureInput{
		OrderID: "order-1", StatusCode: "200", GrossAmount: "100000.00",
		SignatureKey: hex.EncodeToString(digest[:]),
	}
	if !VerifyNotificationSignature(input, secret) {
		t.Fatal("valid notification signature rejected")
	}
	if VerifyNotificationSignature(input, "server-secret") {
		t.Fatal("signature verified with Server Key instead of Signature Secret Key")
	}
	input.GrossAmount = "100000.01"
	if VerifyNotificationSignature(input, secret) {
		t.Fatal("modified gross amount accepted")
	}
}

func TestVerifyNotificationSignatureRejectsMissingAndMalformedValues(t *testing.T) {
	for _, input := range []NotificationSignatureInput{
		{},
		{OrderID: "order-1", StatusCode: "200", GrossAmount: "100000.00", SignatureKey: "not-hex"},
		{OrderID: "order-1", StatusCode: "200", GrossAmount: "100000.00", SignatureKey: "00"},
	} {
		if VerifyNotificationSignature(input, "signature-secret") {
			t.Fatalf("invalid notification signature accepted: %+v", input)
		}
	}
	if VerifyNotificationSignature(NotificationSignatureInput{
		OrderID: "order-1", StatusCode: "200", GrossAmount: "100000.00",
		SignatureKey: "00",
	}, "") {
		t.Fatal("empty Signature Secret Key accepted")
	}
}
