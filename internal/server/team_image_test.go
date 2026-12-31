package server_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func teamPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func TestTeamImageUploadCountsTowardOwnerStorage(t *testing.T) {
	stack := newProtectedStack(t, subscriptionEnv(nil))
	headers := stack.session("team-image@example.com")

	rec := stack.json(http.MethodPost, "/teams/v1/", map[string]string{"name": "Studio"}, headers)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var team map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &team))
	teamID := team["id"].(string)

	pngBytes := teamPNG(t)
	uploadHeaders := map[string]string{}
	for key, value := range headers {
		uploadHeaders[key] = value
	}
	uploadHeaders["Content-Type"] = "image/png"
	rec = stack.do(http.MethodPut, "/teams/v1/"+teamID+"/image", bytes.NewReader(pngBytes), uploadHeaders)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &team))
	imageURL, _ := team["image_url"].(string)
	require.NotEmpty(t, imageURL)

	rec = stack.do(http.MethodGet, imageURL, nil, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "image/jpeg", rec.Header().Get("Content-Type"))
	assert.NotEmpty(t, rec.Body.Bytes())

	imageBytes := len(stack.do(http.MethodGet, imageURL, nil, nil).Body.Bytes())
	rec = stack.do(http.MethodGet, "/subscription/v1/usage", nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var usage map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &usage))
	assert.Equal(t, float64(imageBytes), usage["storage_used_bytes"])

	rec = stack.do(http.MethodDelete, "/teams/v1/"+teamID+"/image", nil, headers)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	rec = stack.do(http.MethodGet, "/subscription/v1/usage", nil, headers)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &usage))
	assert.Equal(t, float64(0), usage["storage_used_bytes"])
}

func TestTeamImageRejectedWhenOwnerStorageIsFull(t *testing.T) {
	stack := newProtectedStack(t, subscriptionEnv(map[string]string{
		"PITAYA_SUBSCRIPTION_FREE_STORAGE": "16",
	}))
	headers := stack.session("team-image-quota@example.com")
	rec := stack.json(http.MethodPost, "/teams/v1/", map[string]string{"name": "Studio"}, headers)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var team map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &team))

	uploadHeaders := map[string]string{}
	for key, value := range headers {
		uploadHeaders[key] = value
	}
	uploadHeaders["Content-Type"] = "image/png"
	rec = stack.do(http.MethodPut, "/teams/v1/"+team["id"].(string)+"/image", bytes.NewReader(teamPNG(t)), uploadHeaders)
	assert.Equal(t, http.StatusInsufficientStorage, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"code":"quota_exceeded"`)
}
