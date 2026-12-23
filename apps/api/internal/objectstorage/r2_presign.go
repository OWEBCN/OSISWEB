package objectstorage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	r2SigningRegion = "auto"
	r2SigningService = "s3"
	maxPresignTTL = 15 * time.Minute
)

// R2Config contains server-side credentials only. Never serialize this value
// or expose it to browser code.
type R2Config struct {
	AccountID       string
	Endpoint        string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
}

// R2Presigner creates narrowly scoped, short-lived S3 Signature V4 URLs for
// one server-generated object UUID at a time. It does not make objects public.
type R2Presigner struct {
	host string
	bucket string
	accessKeyID string
	secretAccessKey string
	now func() time.Time
}

type PresignedObjectURL struct {
	URL string
	ExpiresAt time.Time
	Method string
	// RequiredHeaders must be sent verbatim by the client and are covered by SigV4.
	RequiredHeaders map[string]string
}

func NewR2Presigner(cfg R2Config) (*R2Presigner, error) {
	accountID := strings.TrimSpace(cfg.AccountID)
	bucket := strings.TrimSpace(cfg.Bucket)
	accessKeyID := strings.TrimSpace(cfg.AccessKeyID)
	secretAccessKey := strings.TrimSpace(cfg.SecretAccessKey)
	if accountID == "" || bucket == "" || accessKeyID == "" || secretAccessKey == "" {
		return nil, errors.New("R2 account, bucket, access key ID, and secret access key are required")
	}
	if !validAccountID(accountID) || !validBucket(bucket) || strings.ContainsAny(accessKeyID, "\r\n") || strings.ContainsAny(secretAccessKey, "\r\n") {
		return nil, errors.New("invalid R2 configuration")
	}
	host := accountID + ".r2.cloudflarestorage.com"
	if endpoint := strings.TrimSpace(cfg.Endpoint); endpoint != "" {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.Host != u.Hostname() || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !strings.HasPrefix(u.Host, accountID+".") || !strings.HasSuffix(u.Host, ".r2.cloudflarestorage.com") {
			return nil, errors.New("R2 endpoint must be an HTTPS account endpoint without path, credentials, or query")
		}
		host = u.Host
	}
	return &R2Presigner{
		host: host,
		bucket: bucket,
		accessKeyID: accessKeyID,
		secretAccessKey: secretAccessKey,
		now: time.Now,
	}, nil
}

// PresignUpload returns a PUT URL for exactly one opaque object UUID.
func (p *R2Presigner) PresignUpload(objectID string, ttl time.Duration) (PresignedObjectURL, error) {
	// R2 permits replaying a presigned PUT until expiry. This signed condition
	// makes the key write-once while the object exists, rejecting replays atomically.
	return p.presign("PUT", objectID, ttl, map[string]string{"if-none-match": "*"})
}

// PresignDownload returns a GET URL for exactly one opaque object UUID.
// Callers must authorize the user before asking for this URL.
func (p *R2Presigner) PresignDownload(objectID string, ttl time.Duration) (PresignedObjectURL, error) {
	return p.presign("GET", objectID, ttl, nil)
}

// PresignHead returns a HEAD URL for server-side verification of one opaque object UUID.
// Callers must authorize and scope the evidence record before asking for this URL.
func (p *R2Presigner) PresignHead(objectID string, ttl time.Duration) (PresignedObjectURL, error) {
	return p.presign("HEAD", objectID, ttl, nil)
}

func (p *R2Presigner) presign(method, objectID string, ttl time.Duration, requiredHeaders map[string]string) (PresignedObjectURL, error) {
	if p == nil || p.now == nil || p.host == "" || p.bucket == "" {
		return PresignedObjectURL{}, errors.New("R2 presigner is not configured")
	}
	if !validUUID(objectID) {
		return PresignedObjectURL{}, errors.New("object ID must be a server-generated UUID")
	}
	if ttl < time.Second || ttl > maxPresignTTL || ttl%time.Second != 0 {
		return PresignedObjectURL{}, fmt.Errorf("presigned URL lifetime must be between 1 second and %s", maxPresignTTL)
	}

	now := p.now().UTC()
	dateTime := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	expiresAt := now.Add(ttl)
	scope := date + "/" + r2SigningRegion + "/" + r2SigningService + "/aws4_request"
	credential := p.accessKeyID + "/" + scope

	params := map[string]string{
		"X-Amz-Algorithm": "AWS4-HMAC-SHA256",
		"X-Amz-Content-Sha256": "UNSIGNED-PAYLOAD",
		"X-Amz-Credential": credential,
		"X-Amz-Date": dateTime,
		"X-Amz-Expires": fmt.Sprintf("%d", int64(ttl/time.Second)),
		"X-Amz-SignedHeaders": signedHeaderNames(requiredHeaders),
	}
	canonicalQuery := encodeQuery(params)
	canonicalURI := "/" + awsEncode(p.bucket) + "/" + awsEncode(objectID)
	canonicalHeaders := canonicalHeaderBlock(p.host, requiredHeaders)
	signedHeaders := signedHeaderNames(requiredHeaders)
	canonicalRequest := method + "\n" + canonicalURI + "\n" + canonicalQuery + "\n" + canonicalHeaders + "\n" + signedHeaders + "\nUNSIGNED-PAYLOAD"
	requestHash := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := "AWS4-HMAC-SHA256\n" + dateTime + "\n" + scope + "\n" + hex.EncodeToString(requestHash[:])

	dateKey := hmacSHA256([]byte("AWS4"+p.secretAccessKey), date)
	regionKey := hmacSHA256(dateKey, r2SigningRegion)
	serviceKey := hmacSHA256(regionKey, r2SigningService)
	signingKey := hmacSHA256(serviceKey, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	u := url.URL{
		Scheme: "https",
		Host: p.host,
		Path: "/" + p.bucket + "/" + objectID,
		RawQuery: canonicalQuery + "&X-Amz-Signature=" + signature,
	}
	headers := make(map[string]string, len(requiredHeaders))
	for name, value := range requiredHeaders { headers[name] = value }
	return PresignedObjectURL{URL: u.String(), ExpiresAt: expiresAt, Method: method, RequiredHeaders: headers}, nil
}


func signedHeaderNames(requiredHeaders map[string]string) string {
	names := make([]string, 0, len(requiredHeaders)+1)
	names = append(names, "host")
	for name := range requiredHeaders { names = append(names, strings.ToLower(strings.TrimSpace(name))) }
	sort.Strings(names)
	return strings.Join(names, ";")
}

func canonicalHeaderBlock(host string, requiredHeaders map[string]string) string {
	headers := map[string]string{"host": strings.TrimSpace(host)}
	for name, value := range requiredHeaders {
		headers[strings.ToLower(strings.TrimSpace(name))] = strings.TrimSpace(value)
	}
	names := make([]string, 0, len(headers))
	for name := range headers { names = append(names, name) }
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names { b.WriteString(name); b.WriteByte(':'); b.WriteString(headers[name]); b.WriteByte('\n') }
	return b.String()
}

func hmacSHA256(key []byte, value string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}

func encodeQuery(values map[string]string) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, awsEncode(key)+"="+awsEncode(values[key]))
	}
	return strings.Join(parts, "&")
}

func awsEncode(value string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	for _, c := range []byte(value) {
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hexDigits[c>>4])
		b.WriteByte(hexDigits[c&15])
	}
	return b.String()
}

func validAccountID(value string) bool {
	if len(value) != 32 { return false }
	for _, c := range value {
		if !((c >= 'a' && c <= 'f') || (c >= '0' && c <= '9')) { return false }
	}
	return true
}

func validBucket(value string) bool {
	if len(value) < 3 || len(value) > 63 || strings.HasPrefix(value, "-") || strings.HasSuffix(value, "-") {
		return false
	}
	for _, c := range value {
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') { return false }
	}
	return true
}

func validUUID(value string) bool {
	if len(value) != 36 { return false }
	for i, c := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' { return false }
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
