package evidenceupload

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/objectstorage"
)

type evidenceObjectRoundTripper func(*http.Request) (*http.Response, error)

func (f evidenceObjectRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func evidenceObjectResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}


func evidenceObjectTestPresigner(t *testing.T) *objectstorage.R2Presigner {
	t.Helper()
	presigner, err := objectstorage.NewR2Presigner(objectstorage.R2Config{
		AccountID: "0123456789abcdef0123456789abcdef",
		Bucket: "oweb-private-evidence",
		AccessKeyID: "test-access-key",
		SecretAccessKey: "test-secret-key",
	})
	if err != nil {
		t.Fatalf("create evidence object presigner: %v", err)
	}
	return presigner
}

func TestPutEvidenceObjectWriteOnceReconciliationRequiresExactBytes(t *testing.T) {
	const objectID = "550e8400-e29b-41d4-a716-446655440000"
	const body = "same-private-object-bytes"

	tests := []struct {
		name string
		putStatus int
		getStatus int
		getBody string
		wantGet bool
		wantErr bool
	}{
		{name: "first write succeeds", putStatus: http.StatusOK},
		{name: "existing object matches exactly", putStatus: http.StatusPreconditionFailed, getStatus: http.StatusOK, getBody: body, wantGet: true},
		{name: "existing object differs", putStatus: http.StatusPreconditionFailed, getStatus: http.StatusOK, getBody: "different-object-bytes", wantGet: true, wantErr: true},
		{name: "existing object cannot be verified", putStatus: http.StatusPreconditionFailed, getStatus: http.StatusServiceUnavailable, wantGet: true, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := make([]string, 0, 2)
			client := &http.Client{Transport: evidenceObjectRoundTripper(func(request *http.Request) (*http.Response, error) {
				if request.URL.Path != "/oweb-private-evidence/"+objectID {
					t.Fatalf("storage path = %q, want only the server-generated object UUID", request.URL.Path)
				}
				switch request.Method {
				case http.MethodPut:
					calls = append(calls, request.Method)
					if request.Header.Get("If-None-Match") != "*" {
						t.Fatalf("PUT If-None-Match = %q, want write-once condition", request.Header.Get("If-None-Match"))
					}
					got, err := io.ReadAll(request.Body)
					if err != nil {
						t.Fatalf("read PUT body: %v", err)
					}
					if string(got) != body {
						t.Fatalf("PUT body = %q, want exact submitted bytes", got)
					}
					return evidenceObjectResponse(test.putStatus, ""), nil
				case http.MethodGet:
					calls = append(calls, request.Method)
					return evidenceObjectResponse(test.getStatus, test.getBody), nil
				default:
					t.Fatalf("unexpected storage method %q", request.Method)
					return nil, nil
				}
			})}

			err := putEvidenceObjectWriteOnce(context.Background(), evidenceObjectTestPresigner(t), client, objectID, []byte(body))
			if (err != nil) != test.wantErr {
				t.Fatalf("putEvidenceObjectWriteOnce error = %v, wantErr %v", err, test.wantErr)
			}
			wantCalls := 1
			if test.wantGet {
				wantCalls = 2
			}
			if len(calls) != wantCalls {
				t.Fatalf("storage calls = %v, want %d calls", calls, wantCalls)
			}
		})
	}
}

func TestPutEvidenceObjectWriteOnceRejectsMissingDependencies(t *testing.T) {
	const objectID = "550e8400-e29b-41d4-a716-446655440000"
	client := &http.Client{Transport: evidenceObjectRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("storage transport must not be called")
		return nil, nil
	})}
	if err := putEvidenceObjectWriteOnce(context.Background(), nil, client, objectID, []byte("bytes")); err == nil {
		t.Fatal("expected missing-presigner error")
	}
	if err := putEvidenceObjectWriteOnce(context.Background(), evidenceObjectTestPresigner(t), nil, objectID, []byte("bytes")); err == nil {
		t.Fatal("expected missing-client error")
	}
}
func TestPutEvidenceObjectWriteOnceRejectsInvalidBytesBeforeStorage(t *testing.T) {
	const objectID = "550e8400-e29b-41d4-a716-446655440000"
	client := &http.Client{Transport: evidenceObjectRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("storage transport must not be called for invalid bytes")
		return nil, nil
	})}
	presigner := evidenceObjectTestPresigner(t)
	if err := putEvidenceObjectWriteOnce(context.Background(), presigner, client, objectID, nil); err != objectstorage.ErrEmptyObject {
		t.Fatalf("empty body error = %v, want ErrEmptyObject", err)
	}
	oversized := make([]byte, objectstorage.MaxEvidenceFileBytes+1)
	if err := putEvidenceObjectWriteOnce(context.Background(), presigner, client, objectID, oversized); err != objectstorage.ErrObjectTooLarge {
		t.Fatalf("oversized body error = %v, want ErrObjectTooLarge", err)
	}
}
