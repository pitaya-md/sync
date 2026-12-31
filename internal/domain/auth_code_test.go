package domain_test

import (
	"testing"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/stretchr/testify/assert"
)

func TestValidSignInRedirect(t *testing.T) {
	for _, uri := range []string{
		"http://127.0.0.1:1024/signed-in",
		"http://127.0.0.1:65535/signed-in",
		"http://[::1]:51123/signed-in",
		"pitaya://sign-in",
	} {
		assert.True(t, domain.ValidSignInRedirect(uri), uri)
	}
	for _, uri := range []string{
		"",
		"http://localhost:51123/signed-in",
		"http://127.0.0.1.example.com:51123/signed-in",
		"http://127.0.0.1@example.com:51123/signed-in",
		"http://user@127.0.0.1:51123/signed-in",
		"https://127.0.0.1:51123/signed-in",
		"http://127.0.0.1/signed-in",
		"http://127.0.0.1:1023/signed-in",
		"http://127.0.0.1:65536/signed-in",
		"http://127.0.0.1:051123/signed-in",
		"http://127.0.0.1:51123/other",
		"http://127.0.0.1:51123/signed-in/",
		"http://127.0.0.1:51123/signed-in?next=x",
		"http://127.0.0.1:51123/signed-in#x",
		"http://127.0.0.1:51123/signed-in\n",
		"HTTP://127.0.0.1:51123/signed-in",
		"pitaya://sign-in/",
		"pitaya://sign-in?x=1",
		"pitaya://reset-password",
	} {
		assert.False(t, domain.ValidSignInRedirect(uri), uri)
	}
}

func TestValidIdentityRedirect(t *testing.T) {
	const local = "http://localhost:8787/marketplace/signed-in"
	assert.True(t, domain.ValidIdentityRedirect("https://pitaya.example/marketplace/signed-in", false))
	assert.True(t, domain.ValidIdentityRedirect(local, true))
	assert.False(t, domain.ValidIdentityRedirect(local, false))
	for _, uri := range []string{
		"",
		"https://pitaya.example",
		"https://user@pitaya.example/signed-in",
		"https://pitaya.example/signed-in?next=x",
		"https://pitaya.example/signed-in?",
		"https://pitaya.example/signed-in#",
		"http://pitaya.example/signed-in",
		"pitaya://sign-in",
		"javascript:alert(1)",
	} {
		assert.False(t, domain.ValidIdentityRedirect(uri, true), uri)
	}
}
