package middleware_test

import (
	"time"

	"testing"

	"github.com/pitaya-md/sync/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

func TestKeyedLimiterEvictionKeepsSpentBudget(t *testing.T) {
	limiter := middleware.NewKeyedLimiter(rate.Every(time.Hour), 1, 2)
	ok, _ := limiter.Allow("victim")
	require.True(t, ok)
	ok, _ = limiter.Allow("victim")
	require.False(t, ok)

	for _, key := range []string{"filler-1", "filler-2", "filler-3"} {
		limiter.Allow(key)
	}

	ok, _ = limiter.Allow("victim")
	assert.False(t, ok, "eviction must not hand a spent key a fresh burst")
}
