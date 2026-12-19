package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	defaultMemory      uint32 = 19 * 1024
	defaultIterations  uint32 = 2
	defaultParallelism uint8  = 1
	saltLength                = 16
	keyLength                 = 32
	maxPasswordBytes          = 1024
	maxMemoryKiB       uint32 = 256 * 1024
	maxIterations      uint32 = 10
	maxParallelism     uint8  = 8
)

var (
	ErrEmptyPassword   = errors.New("password must not be empty")
	ErrPasswordTooLong = errors.New("password exceeds maximum length")
	ErrInvalidHash     = errors.New("invalid or unsupported password hash")
)

// Hash creates an Argon2id PHC-style encoded password hash.
// Parameters follow the OWASP baseline: 19 MiB memory, 2 iterations, 1 lane.
func Hash(plain string) (string, error) {
	if err := validatePassword(plain); err != nil {
		return "", err
	}

	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}

	key := argon2.IDKey([]byte(plain), salt, defaultIterations, defaultMemory, defaultParallelism, keyLength)
	encoded := fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		defaultMemory,
		defaultIterations,
		defaultParallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
	return encoded, nil
}

// Verify checks a plaintext password against an encoded Argon2id hash.
// Malformed hashes return ErrInvalidHash; password mismatches return false, nil.
func Verify(encoded, plain string) (bool, error) {
	if err := validatePassword(plain); err != nil {
		return false, err
	}

	params, salt, expected, err := decodeHash(encoded)
	if err != nil {
		return false, err
	}

	actual := argon2.IDKey([]byte(plain), salt, params.iterations, params.memory, params.parallelism, uint32(len(expected)))
	if subtle.ConstantTimeCompare(actual, expected) != 1 {
		return false, nil
	}
	return true, nil
}

func validatePassword(plain string) error {
	if plain == "" {
		return ErrEmptyPassword
	}
	if len([]byte(plain)) > maxPasswordBytes {
		return ErrPasswordTooLong
	}
	return nil
}

type parameters struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
}

func decodeHash(encoded string) (parameters, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return parameters{}, nil, nil, ErrInvalidHash
	}

	var params parameters
	values := strings.Split(parts[3], ",")
	if len(values) != 3 {
		return parameters{}, nil, nil, ErrInvalidHash
	}
	seen := map[string]bool{}
	for _, value := range values {
		pair := strings.SplitN(value, "=", 2)
		if len(pair) != 2 || seen[pair[0]] {
			return parameters{}, nil, nil, ErrInvalidHash
		}
		seen[pair[0]] = true
		switch pair[0] {
		case "m":
			n, err := strconv.ParseUint(pair[1], 10, 32)
			if err != nil {
				return parameters{}, nil, nil, ErrInvalidHash
			}
			params.memory = uint32(n)
		case "t":
			n, err := strconv.ParseUint(pair[1], 10, 32)
			if err != nil {
				return parameters{}, nil, nil, ErrInvalidHash
			}
			params.iterations = uint32(n)
		case "p":
			n, err := strconv.ParseUint(pair[1], 10, 8)
			if err != nil {
				return parameters{}, nil, nil, ErrInvalidHash
			}
			params.parallelism = uint8(n)
		default:
			return parameters{}, nil, nil, ErrInvalidHash
		}
	}
	if len(seen) != 3 ||
		params.memory < 8*1024 || params.memory > maxMemoryKiB ||
		params.iterations == 0 || params.iterations > maxIterations ||
		params.parallelism == 0 || params.parallelism > maxParallelism {
		return parameters{}, nil, nil, ErrInvalidHash
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return parameters{}, nil, nil, ErrInvalidHash
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) < 16 || len(expected) > 64 {
		return parameters{}, nil, nil, ErrInvalidHash
	}

	return params, salt, expected, nil
}
