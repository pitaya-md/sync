package validate

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEmailAcceptsPlainAddresses(t *testing.T) {
	assert.True(t, Email("user@example.com"))
	assert.True(t, Email("  user@example.com  "))
	assert.True(t, Email("user+tag@example.co.uk"))
}

func TestEmailRejectsInvalidAddresses(t *testing.T) {
	assert.False(t, Email(""))
	assert.False(t, Email("not-an-email"))
	assert.False(t, Email("user@"))
	assert.False(t, Email("User <user@example.com>"))
	assert.False(t, Email("user@example.com, other@example.com"))
}
