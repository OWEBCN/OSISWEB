package objectstorage

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func testPresigner(t *testing.T) *R2Presigner {
	t.Helper()
	p, err := NewR2Presigner(R2Config{
		AccountID: "0123456789abcdef0123456789abcdef",
		Bucket: "oweb-private-evidence",
		AccessKeyID: "test-access-key",
		SecretAccessKey: "test-secret-key",
	})
	if err != nil { t.Fatal(err) }
	p.now = func() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC) }
	return p
}

func TestPresignUploadIsScopedToOpaqueObjectAndExpires(t *testing.T) {
	p := testPresigner(t)
	got, err := p.PresignUpload("123e4567-e89b-12d3-a456-426614174000", 5*time.Minute)
	if err != nil { t.Fatal(err) }
	u, err := url.Parse(got.URL)
	if err != nil { t.Fatal(err) }
	if u.Scheme != "https" || u.Host != "0123456789abcdef0123456789abcdef.r2.cloudflarestorage.com" {
		t.Fatalf("unexpected private R2 endpoint: %s", got.URL)
	}
	if u.Path != "/oweb-private-evidence/123e4567-e89b-12d3-a456-426614174000" {
		t.Fatalf("unexpected object path: %s", u.Path)
	}
	q := u.Query()
	if q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" ||
		q.Get("X-Amz-Content-Sha256") != "UNSIGNED-PAYLOAD" ||
		q.Get("X-Amz-Expires") != "300" ||
		q.Get("X-Amz-SignedHeaders") != "host;if-none-match" ||
		q.Get("X-Amz-Signature") == "" {
		t.Fatalf("invalid SigV4 query parameters: %v", q)
	}
	if got.Method != "PUT" || got.RequiredHeaders["if-none-match"] != "*" || len(got.RequiredHeaders) != 1 || !got.ExpiresAt.Equal(time.Date(2026, 12, 22, 12, 5, 0, 0, time.UTC)) {
		t.Fatalf("unexpected upload method/expiry: %+v", got)
	}
	if strings.Contains(got.URL, "test-secret-key") {
		t.Fatal("secret access key leaked into URL")
	}
}

func TestR2PresignerAcceptsConfiguredJurisdictionEndpoint(t *testing.T) {
	cfg := R2Config{
		AccountID: "0123456789abcdef0123456789abcdef",
		Endpoint: "https://0123456789abcdef0123456789abcdef.eu.r2.cloudflarestorage.com",
		Bucket: "oweb-private-evidence",
		AccessKeyID: "test-access-key",
		SecretAccessKey: "test-secret-key",
	}
	p, err := NewR2Presigner(cfg)
	if err != nil { t.Fatal(err) }
	p.now = func() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC) }
	got, err := p.PresignDownload("123e4567-e89b-12d3-a456-426614174000", time.Minute)
	if err != nil { t.Fatal(err) }
	u, err := url.Parse(got.URL)
	if err != nil { t.Fatal(err) }
	if u.Host != "0123456789abcdef0123456789abcdef.eu.r2.cloudflarestorage.com" {
		t.Fatalf("unexpected jurisdiction endpoint: %s", u.Host)
	}
}

func TestR2PresignerRejectsUnsafeEndpoint(t *testing.T) {
	cfg := R2Config{
		AccountID: "0123456789abcdef0123456789abcdef",
		Endpoint: "http://attacker.example",
		Bucket: "oweb-private-evidence",
		AccessKeyID: "test-access-key",
		SecretAccessKey: "test-secret-key",
	}
	if _, err := NewR2Presigner(cfg); err == nil {
		t.Fatal("expected insecure endpoint to be rejected")
	}
}

func TestPresignDownloadUsesGET(t *testing.T) {
	got, err := testPresigner(t).PresignDownload("123e4567-e89b-12d3-a456-426614174000", time.Minute)
	if err != nil { t.Fatal(err) }
	if got.Method != "GET" { t.Fatalf("method = %q, want GET", got.Method) }
}

func TestPresignRejectsCallerControlledObjectKeysAndUnsafeLifetime(t *testing.T) {
	p := testPresigner(t)
	for _, tc := range []struct { id string; ttl time.Duration }{
		{"../../private", time.Minute},
		{"not-a-uuid", time.Minute},
		{"123e4567-e89b-12d3-a456-426614174000", 0},
		{"123e4567-e89b-12d3-a456-426614174000", 500*time.Millisecond},
		{"123e4567-e89b-12d3-a456-426614174000", 16*time.Minute},
	} {
		if _, err := p.PresignUpload(tc.id, tc.ttl); err == nil {
			t.Fatalf("expected rejection for object=%q ttl=%s", tc.id, tc.ttl)
		}
	}
}

func TestNewR2PresignerRequiresPrivateConfiguration(t *testing.T) {
	for _, cfg := range []R2Config{
		{},
		{AccountID: "account", Bucket: "bucket", AccessKeyID: "key", SecretAccessKey: "secret"},
		{AccountID: "0123456789abcdef0123456789abcdef", Bucket: "Invalid_Bucket", AccessKeyID: "key", SecretAccessKey: "secret"},
	} {
		if _, err := NewR2Presigner(cfg); err == nil {
			t.Fatalf("expected invalid configuration to be rejected: %+v", cfg)
		}
	}
}

func TestPresignHeadUsesHEADForServerSideVerification(t *testing.T) {
	got, err := testPresigner(t).PresignHead("123e4567-e89b-12d3-a456-426614174000", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if got.Method != "HEAD" {
		t.Fatalf("method = %q, want HEAD", got.Method)
	}
	u, err := url.Parse(got.URL)
	if err != nil {
		t.Fatal(err)
	}
	if u.Query().Get("X-Amz-Expires") != "60" || u.Query().Get("X-Amz-Signature") == "" {
		t.Fatalf("expected a signed, expiring HEAD URL: %s", got.URL)
	}
}

func TestPresignUploadIsWriteOnceAndSignsRequiredHeader(t *testing.T) {
	got, err := testPresigner(t).PresignUpload("123e4567-e89b-12d3-a456-426614174000", time.Minute)
	if err != nil { t.Fatal(err) }
	u, err := url.Parse(got.URL)
	if err != nil { t.Fatal(err) }
	if u.Query().Get("X-Amz-SignedHeaders") != "host;if-none-match" {
		t.Fatalf("signed headers = %q, want host;if-none-match", u.Query().Get("X-Amz-SignedHeaders"))
	}
	if got.RequiredHeaders["if-none-match"] != "*" {
		t.Fatalf("required headers = %#v, want If-None-Match: *", got.RequiredHeaders)
	}
}

func TestPresignReadURLsDoNotRequireUploadHeaders(t *testing.T) {
	for _, tc := range []struct { name string; call func() (PresignedObjectURL,error) }{
		{"GET", func()(PresignedObjectURL,error){ return testPresigner(t).PresignDownload("123e4567-e89b-12d3-a456-426614174000", time.Minute) }},
		{"HEAD", func()(PresignedObjectURL,error){ return testPresigner(t).PresignHead("123e4567-e89b-12d3-a456-426614174000", time.Minute) }},
	} {
		got, err := tc.call()
		if err != nil { t.Fatal(err) }
		if len(got.RequiredHeaders) != 0 { t.Fatalf("%s required headers = %#v", tc.name, got.RequiredHeaders) }
		u, err := url.Parse(got.URL)
		if err != nil { t.Fatal(err) }
		if u.Query().Get("X-Amz-SignedHeaders") != "host" { t.Fatalf("%s signed headers = %q", tc.name, u.Query().Get("X-Amz-SignedHeaders")) }
	}
}


func TestPresignDownloadIsShortLivedAndScopedToOpaqueObject(t *testing.T) {
	const objectID = "123e4567-e89b-12d3-a456-426614174000"
	got, err := testPresigner(t).PresignDownload(objectID, 2*time.Minute)
	if err != nil {
		t.Fatalf("PresignDownload: %v", err)
	}
	u, err := url.Parse(got.URL)
	if err != nil {
		t.Fatalf("parse download URL: %v", err)
	}
	if got.Method != "GET" {
		t.Fatalf("method = %q, want GET", got.Method)
	}
	if u.Path != "/oweb-private-evidence/"+objectID {
		t.Fatalf("path = %q, want one opaque object key", u.Path)
	}
	if u.Query().Get("X-Amz-Expires") != "120" || u.Query().Get("X-Amz-Signature") == "" {
		t.Fatalf("download URL is not signed for a two-minute lifetime: %s", got.URL)
	}
	if strings.Contains(got.URL, objectID) == false || strings.Contains(got.URL, "test-secret-key") {
		t.Fatalf("download URL did not retain its opaque key or leaked secret material")
	}
	if !got.ExpiresAt.Equal(time.Date(2026, 12, 22, 12, 2, 0, 0, time.UTC)) {
		t.Fatalf("expires at = %s, want fixed test time plus two minutes", got.ExpiresAt)
	}
}
