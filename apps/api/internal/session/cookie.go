package session

import (
	"errors"
	"net/http"
	"time"
)

const CookieName = "__Host-oweb_session"

// SetCookie writes the opaque session token only to a Secure, HttpOnly,
// host-only cookie. The cookie expiry never exceeds the effective server expiry.
func SetCookie(w http.ResponseWriter, token string, expiresAt time.Time) error {
	if _, err := hashToken(token); err != nil {
		return err
	}
	if expiresAt.IsZero() || !expiresAt.After(time.Now()) {
		return errors.New("session cookie expiry must be in the future")
	}

	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt.UTC(),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// ClearCookie expires the browser cookie using the same host-only cookie scope.
func ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(1, 0).UTC(),
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
