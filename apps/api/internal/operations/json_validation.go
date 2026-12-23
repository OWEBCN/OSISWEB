package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode"
)

// rejectDuplicateOperationsJSONKeys rejects duplicate object keys at every
// nesting level. encoding/json otherwise accepts duplicates and applies the
// last value, including case-insensitive matches to struct field names.
func rejectDuplicateOperationsJSONKeys(body []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := consumeOperationsJSONValue(decoder); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request must contain one JSON value")
		}
		return err
	}
	return nil
}

func validateOperationsJSONBody(w http.ResponseWriter, r *http.Request, maxBytes int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return false
	}
	if err := rejectDuplicateOperationsJSONKeys(body); err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return true
}

func decodeOperationsJSON(w http.ResponseWriter, r *http.Request, target any, maxBytes int64) bool {
	if !validateOperationsJSONBody(w, r, maxBytes) {
		return false
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeOperationsError(w, http.StatusBadRequest)
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeOperationsError(w, http.StatusBadRequest)
		return false
	}
	return true
}

func canonicalOperationsJSONKey(key string) string {
	var builder strings.Builder
	for _, current := range key {
		canonical := current
		for folded := unicode.SimpleFold(current); folded != current; folded = unicode.SimpleFold(folded) {
			if folded < canonical {
				canonical = folded
			}
		}
		builder.WriteRune(canonical)
	}
	return builder.String()
}

func consumeOperationsJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("JSON object key must be a string")
			}
			foldedKey := canonicalOperationsJSONKey(key)
			if _, exists := seen[foldedKey]; exists {
				return errors.New("duplicate JSON object key")
			}
			seen[foldedKey] = struct{}{}
			if err := consumeOperationsJSONValue(decoder); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim('}') {
			return errors.New("malformed JSON object")
		}
	case '[':
		for decoder.More() {
			if err := consumeOperationsJSONValue(decoder); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim(']') {
			return errors.New("malformed JSON array")
		}
	default:
		return errors.New("unexpected JSON delimiter")
	}
	return nil
}
