// Package attach signs private attachment download URLs.
//
// The signing key is derived from the user JWT secret so no extra configuration
// key is required. A URL carries the attachment ID, the viewer ID and an expiry;
// possession of a valid signature only identifies the claimed viewer. The
// download handler re-checks the viewer's current permissions on every request,
// so a revoked friendship or removed group member loses access immediately even
// while a signed URL is still unexpired.
package attach

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"
)

// TTL is the lifetime of a signed attachment URL.
const TTL = time.Hour

// deriveKey derives the attachment signing key from a configured secret.
func deriveKey(secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("tarot/usr/attachment-url/v1"))
	return mac.Sum(nil)
}

func payload(id, viewer uint, exp int64) []byte {
	return []byte(fmt.Sprintf("%d|%d|%d", id, viewer, exp))
}

// Sign returns the hex HMAC for <id>|<viewer>|<exp>.
func Sign(secret string, id, viewer uint, exp int64) string {
	mac := hmac.New(sha256.New, deriveKey(secret))
	mac.Write(payload(id, viewer, exp))
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify reports whether sig matches the expected HMAC in constant time.
func Verify(secret string, id, viewer uint, exp int64, sig string) bool {
	want := Sign(secret, id, viewer, exp)
	return hmac.Equal([]byte(want), []byte(sig))
}

// URL builds the signed root-relative download URL.
func URL(id, viewer uint, exp int64, sig string) string {
	return fmt.Sprintf("/usr/api/v1/attachment/%d?u=%d&e=%d&s=%s", id, viewer, exp, sig)
}

// SignedURL signs the attachment for the viewer at now and returns the URL.
func SignedURL(secret string, id, viewer uint, now time.Time) string {
	exp := now.Add(TTL).Unix()
	return URL(id, viewer, exp, Sign(secret, id, viewer, exp))
}

// ParseExp parses the expiry query parameter.
func ParseExp(raw string) (int64, bool) {
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}
