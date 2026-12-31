package httpx

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeJSONRejectsTrailingData(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"status":"ok"}{"extra":true}`))
	rec := httptest.NewRecorder()
	var dst StatusPayload
	require.False(t, DecodeJSON(rec, req, &dst))
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestDecodeJSONAcceptsUnknownFields(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"status":"ok","extra":true}`))
	rec := httptest.NewRecorder()
	var dst StatusPayload
	require.True(t, DecodeJSON(rec, req, &dst))
	assert.Equal(t, "ok", dst.Status)
}

func TestDecodeJSONAcceptsSingleValue(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"status":"ok"}`))
	rec := httptest.NewRecorder()
	var dst StatusPayload
	require.True(t, DecodeJSON(rec, req, &dst))
	assert.Equal(t, "ok", dst.Status)
}
