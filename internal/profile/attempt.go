package profile

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"time"
)

const (
	attemptTTL       = 10 * time.Minute
	attemptBytes     = 24
	attemptFullBytes = attemptBytes + sha256.Size
)

type attempts struct{ key []byte }

func (a attempts) start(session string, now time.Time) string {
	attempt := make([]byte, attemptBytes, attemptFullBytes)
	binary.BigEndian.PutUint64(attempt, uint64(now.Add(attemptTTL).Unix()))
	_, _ = rand.Read(attempt[8:])
	return base64.RawURLEncoding.EncodeToString(append(attempt, a.sign("state", session, attempt)...))
}

func (a attempts) valid(state, session string, now time.Time) bool {
	raw, err := base64.RawURLEncoding.DecodeString(state)
	if err != nil || len(raw) != attemptFullBytes {
		return false
	}
	attempt := raw[:attemptBytes]
	return hmac.Equal(raw[attemptBytes:], a.sign("state", session, attempt)) && now.Unix() < int64(binary.BigEndian.Uint64(attempt))
}

func (a attempts) verifier(state string) string {
	return base64.RawURLEncoding.EncodeToString(a.sign("verifier", "", []byte(state)))
}

func (a attempts) challenge(state string) string {
	sum := sha256.Sum256([]byte(a.verifier(state)))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (a attempts) sign(purpose, session string, value []byte) []byte {
	mac := hmac.New(sha256.New, a.key)
	mac.Write([]byte(purpose + ":" + session + ":"))
	mac.Write(value)
	return mac.Sum(nil)
}
