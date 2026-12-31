package auth

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestLoginThrottleStillLocksNewKeysWhenFull(t *testing.T) {
	throttle := NewLoginThrottle(2)
	now := time.Now()
	throttle.now = func() time.Time { return now }
	for i := range throttleMaxEntries {
		throttle.Fail("filler-" + strconv.Itoa(i))
	}

	for range 3 {
		throttle.Fail("victim")
	}

	assert.Positive(t, throttle.Blocked("victim"), "a new key must still be throttled when the map is full")
}
