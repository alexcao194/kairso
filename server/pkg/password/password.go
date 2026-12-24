// Package password hashes and checks passwords with argon2id.
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	MinLength = 8
	// MaxLength (bytes) only bounds the work done for a request.
	MaxLength = 256

	memory  = 19 * 1024 // KiB, OWASP's argon2id baseline
	passes  = 2
	threads = 1
	saltLen = 16
	keyLen  = 32
)

var (
	ErrTooShort = fmt.Errorf("Mật khẩu phải có ít nhất %d ký tự", MinLength)
	ErrTooLong  = errors.New("Mật khẩu quá dài")
)

// Each hash takes about 19 MiB, so only a few run at once however many requests arrive.
var slots = make(chan struct{}, 4)

func acquire(ctx context.Context) error {
	select {
	case slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Check applies the password rules.
func Check(pw string) error {
	if utf8.RuneCountInString(pw) < MinLength {
		return ErrTooShort
	}
	if len(pw) > MaxLength {
		return ErrTooLong
	}
	return nil
}

// Hash returns a PHC string ("$argon2id$v=19$m=…,t=…,p=…$salt$key").
func Hash(ctx context.Context, pw string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	if err := acquire(ctx); err != nil {
		return "", err
	}
	defer func() { <-slots }()
	key := argon2.IDKey([]byte(pw), salt, passes, memory, threads, keyLen)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, passes, threads, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// dummy is verified when there is no real hash, so a missing account takes as long as a wrong password.
const dummy = "$argon2id$v=19$m=19456,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// Verify reports whether pw matches hash. An empty hash never matches but costs the same time.
func Verify(ctx context.Context, pw, hash string) (bool, error) {
	real := hash != ""
	if !real {
		hash = dummy
	}
	if len(pw) > MaxLength {
		return false, nil
	}
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("password: unknown hash format")
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false, fmt.Errorf("password: %w", err)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("password: %w", err)
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("password: %w", err)
	}
	if err := acquire(ctx); err != nil {
		return false, err
	}
	defer func() { <-slots }()
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1 && real, nil
}
