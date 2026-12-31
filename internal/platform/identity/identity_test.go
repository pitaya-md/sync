package identity

import (
	"crypto/ecdh"
	"encoding/json"
	"os"
	"testing"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/authkey"
	"github.com/stretchr/testify/require"
)

type appVectors struct {
	Account struct {
		Password            string `json:"password"`
		Salt                []byte `json:"salt"`
		AuthKey             string `json:"authKey"`
		WrapNonce           []byte `json:"wrapNonce"`
		EncryptedPrivateKey []byte `json:"encryptedPrivateKey"`
	} `json:"account"`
	Identity struct {
		PrivateKey []byte `json:"privateKey"`
		PublicKey  []byte `json:"publicKey"`
	} `json:"identity"`
	Recovery struct {
		RecoveryKey               string `json:"recoveryKey"`
		RecoveryWrappedPrivateKey []byte `json:"recoveryWrappedPrivateKey"`
		Nonce                     []byte `json:"nonce"`
		Texts                     []struct {
			Text  string `json:"text"`
			Bytes []byte `json:"bytes"`
		} `json:"texts"`
	} `json:"recovery"`
}

func loadVectors(t *testing.T) (appVectors, Account) {
	t.Helper()
	content, err := os.ReadFile("testdata/keys.json")
	require.NoError(t, err)
	var vectors appVectors
	require.NoError(t, json.Unmarshal(content, &vectors))
	return vectors, Account{
		Salt:                      vectors.Account.Salt,
		PublicKey:                 vectors.Identity.PublicKey,
		EncryptedPrivateKey:       vectors.Account.EncryptedPrivateKey,
		RecoveryWrappedPrivateKey: vectors.Recovery.RecoveryWrappedPrivateKey,
	}
}

func TestKeysMatchTheApp(t *testing.T) {
	vectors, _ := loadVectors(t)
	private, err := ecdh.X25519().NewPrivateKey(vectors.Identity.PrivateKey)
	require.NoError(t, err)

	wrapping, err := derive(authkey.Master(vectors.Account.Password, vectors.Account.Salt), wrapInfo)
	require.NoError(t, err)
	wrapped, err := wrap(wrapping, vectors.Account.WrapNonce, private)
	require.NoError(t, err)
	require.Equal(t, vectors.Account.EncryptedPrivateKey, wrapped)

	for _, text := range vectors.Recovery.Texts {
		key, err := parseRecoveryKey(text.Text)
		if text.Bytes == nil {
			require.ErrorIs(t, err, ErrInvalidRecoveryKey, "%q", text.Text)
			continue
		}
		require.NoError(t, err, "%q", text.Text)
		require.Equal(t, text.Bytes, key, "%q", text.Text)
	}
	key, err := parseRecoveryKey(vectors.Recovery.RecoveryKey)
	require.NoError(t, err)
	require.Equal(t, vectors.Recovery.RecoveryKey, printRecoveryKey(key))
	wrapping, err = recoveryWrapKey(key)
	require.NoError(t, err)
	wrapped, err = wrap(wrapping, vectors.Recovery.Nonce, private)
	require.NoError(t, err)
	require.Equal(t, vectors.Recovery.RecoveryWrappedPrivateKey, wrapped)
}

func TestTheSamePrivateKeySurvivesEveryChange(t *testing.T) {
	vectors, account := loadVectors(t)

	change, err := ChangePassword(account, vectors.Account.Password, "second password")
	require.NoError(t, err)
	require.Equal(t, vectors.Account.AuthKey, change.CurrentAuthKey)
	require.NotEqual(t, change.CurrentAuthKey, change.New.AuthKey)
	require.True(t, domain.ValidWrappedKey(change.New.EncryptedPrivateKey))
	account.Salt, account.EncryptedPrivateKey = change.New.Salt, change.New.EncryptedPrivateKey

	_, err = ReplaceRecoveryKey(account, vectors.Account.Password)
	require.ErrorIs(t, err, ErrWrongPassword)
	recovery, err := ReplaceRecoveryKey(account, "second password")
	require.NoError(t, err)
	require.Equal(t, change.New.AuthKey, recovery.CurrentAuthKey)
	account.RecoveryWrappedPrivateKey = recovery.New.RecoveryWrappedPrivateKey

	_, err = Recover(account, vectors.Recovery.RecoveryKey, "third password")
	require.ErrorIs(t, err, ErrWrongRecoveryKey)
	recovered, err := Recover(account, recovery.New.RecoveryKey, "third password")
	require.NoError(t, err)
	account.Salt, account.EncryptedPrivateKey = recovered.Salt, recovered.EncryptedPrivateKey
	_, private, err := openWithPassword(account, "third password")
	require.NoError(t, err)
	require.Equal(t, vectors.Identity.PrivateKey, private.Bytes())

	account.PublicKey = make([]byte, 32)
	_, err = ChangePassword(account, "third password", "fourth password")
	require.Error(t, err)
}

func TestNewKeysOpenWithTheirPasswordAndRecoveryKey(t *testing.T) {
	keys, err := Create("a password")
	require.NoError(t, err)
	account := Account{
		Salt:                      keys.Password.Salt,
		PublicKey:                 keys.PublicKey,
		EncryptedPrivateKey:       keys.Password.EncryptedPrivateKey,
		RecoveryWrappedPrivateKey: keys.Recovery.RecoveryWrappedPrivateKey,
	}
	_, err = ChangePassword(account, "a password", "another password")
	require.NoError(t, err)
	_, err = Recover(account, keys.Recovery.RecoveryKey, "another password")
	require.NoError(t, err)

	withoutKeys, err := ChangePassword(Account{Salt: keys.Password.Salt}, "a password", "another password")
	require.NoError(t, err)
	require.Equal(t, keys.Password.AuthKey, withoutKeys.CurrentAuthKey)
	require.Empty(t, withoutKeys.New.EncryptedPrivateKey)
	require.Len(t, withoutKeys.New.Salt, domain.KDFSaltSize)
}
