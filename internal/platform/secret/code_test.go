package secret

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeCode(t *testing.T) {
	got, ok := NormalizeCode(" 7f3k-9qxm ")
	assert.True(t, ok)
	assert.Equal(t, "7F3K9QXM", got)

	got, ok = NormalizeCode("OIL0-ABCD")
	assert.True(t, ok)
	assert.Equal(t, "0110ABCD", got)

	_, ok = NormalizeCode("7F3K-9QX")
	assert.False(t, ok)
	_, ok = NormalizeCode("7F3K-9QXU")
	assert.False(t, ok)
}
