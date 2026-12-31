package identity

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"

	"github.com/pitaya-md/sync/internal/platform/authkey"
)

const (
	wrapInfo     = "cortex/wrap/v1"
	recoveryInfo = "cortex/recovery/v1"
	keySize      = 32
	saltSize     = 16
)

var (
	ErrWrongPassword      = errors.New("the password does not open the private key")
	ErrWrongRecoveryKey   = errors.New("the recovery key does not open the private key")
	ErrInvalidRecoveryKey = errors.New("the text is not a recovery key")

	errWrongKey = errors.New("the key does not open the private key")
)

type Account struct {
	Salt                      []byte
	PublicKey                 []byte
	EncryptedPrivateKey       []byte
	RecoveryWrappedPrivateKey []byte
}

type PasswordKeys struct {
	AuthKey             string
	Salt                []byte
	EncryptedPrivateKey []byte
}

type PasswordChange struct {
	CurrentAuthKey string
	New            PasswordKeys
}

type RecoveryKeyChange struct {
	CurrentAuthKey string
	New            RecoveryKeys
}

type RecoveryKeys struct {
	RecoveryKey               string
	RecoveryWrappedPrivateKey []byte
}

type NewAccountKeys struct {
	Password  PasswordKeys
	Recovery  RecoveryKeys
	PublicKey []byte
}

func ChangePassword(account Account, currentPassword, newPassword string) (PasswordChange, error) {
	authKey, private, err := openWithPassword(account, currentPassword)
	if err != nil {
		return PasswordChange{}, err
	}
	next, err := protectWithPassword(private, newPassword)
	return PasswordChange{CurrentAuthKey: authKey, New: next}, err
}

func ReplaceRecoveryKey(account Account, password string) (RecoveryKeyChange, error) {
	authKey, private, err := openWithPassword(account, password)
	if err != nil {
		return RecoveryKeyChange{}, err
	}
	if private == nil {
		return RecoveryKeyChange{}, errors.New("the account has no private key")
	}
	next, err := protectWithNewRecoveryKey(private)
	return RecoveryKeyChange{CurrentAuthKey: authKey, New: next}, err
}

func Recover(account Account, recoveryKey, newPassword string) (PasswordKeys, error) {
	key, err := parseRecoveryKey(recoveryKey)
	if err != nil {
		return PasswordKeys{}, err
	}
	wrapping, err := recoveryWrapKey(key)
	if err != nil {
		return PasswordKeys{}, err
	}
	private, err := unwrap(wrapping, account.RecoveryWrappedPrivateKey, account.PublicKey)
	if errors.Is(err, errWrongKey) {
		return PasswordKeys{}, ErrWrongRecoveryKey
	}
	if err != nil {
		return PasswordKeys{}, err
	}
	return protectWithPassword(private, newPassword)
}

func Create(password string) (NewAccountKeys, error) {
	private, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return NewAccountKeys{}, err
	}
	byPassword, err := protectWithPassword(private, password)
	if err != nil {
		return NewAccountKeys{}, err
	}
	byRecoveryKey, err := protectWithNewRecoveryKey(private)
	return NewAccountKeys{Password: byPassword, Recovery: byRecoveryKey, PublicKey: private.PublicKey().Bytes()}, err
}

func openWithPassword(account Account, password string) (string, *ecdh.PrivateKey, error) {
	master := authkey.Master(password, account.Salt)
	authKey, err := authkey.FromMaster(master)
	if err != nil || len(account.EncryptedPrivateKey) == 0 {
		return authKey, nil, err
	}
	wrapping, err := derive(master, wrapInfo)
	if err != nil {
		return "", nil, err
	}
	private, err := unwrap(wrapping, account.EncryptedPrivateKey, account.PublicKey)
	if errors.Is(err, errWrongKey) {
		return "", nil, ErrWrongPassword
	}
	return authKey, private, err
}

func protectWithPassword(private *ecdh.PrivateKey, password string) (PasswordKeys, error) {
	salt := randomBytes(saltSize)
	master := authkey.Master(password, salt)
	authKey, err := authkey.FromMaster(master)
	if err != nil || private == nil {
		return PasswordKeys{AuthKey: authKey, Salt: salt}, err
	}
	wrapping, err := derive(master, wrapInfo)
	if err != nil {
		return PasswordKeys{}, err
	}
	wrapped, err := wrap(wrapping, randomNonce(), private)
	return PasswordKeys{AuthKey: authKey, Salt: salt, EncryptedPrivateKey: wrapped}, err
}

func protectWithNewRecoveryKey(private *ecdh.PrivateKey) (RecoveryKeys, error) {
	key := randomBytes(keySize)
	wrapping, err := recoveryWrapKey(key)
	if err != nil {
		return RecoveryKeys{}, err
	}
	wrapped, err := wrap(wrapping, randomNonce(), private)
	return RecoveryKeys{RecoveryKey: printRecoveryKey(key), RecoveryWrappedPrivateKey: wrapped}, err
}

func recoveryWrapKey(key []byte) ([]byte, error) {
	return derive(key, recoveryInfo)
}

func derive(secret []byte, info string) ([]byte, error) {
	return hkdf.Key(sha256.New, secret, nil, info, keySize)
}

func wrap(key, nonce []byte, private *ecdh.PrivateKey) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	return gcm.Seal(bytes.Clone(nonce), nonce, private.Bytes(), nil), nil
}

func unwrap(key, wrapped, publicKey []byte) (*ecdh.PrivateKey, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(wrapped) != gcm.NonceSize()+keySize+gcm.Overhead() {
		return nil, errors.New("the wrapped key has the wrong size")
	}
	raw, err := gcm.Open(nil, wrapped[:gcm.NonceSize()], wrapped[gcm.NonceSize():], nil)
	if err != nil {
		return nil, errWrongKey
	}
	private, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(private.PublicKey().Bytes(), publicKey) {
		return nil, errors.New("the private key does not belong to the public key of the account")
	}
	return private, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func randomNonce() []byte {
	return randomBytes(12)
}

func randomBytes(size int) []byte {
	value := make([]byte, size)
	_, _ = rand.Read(value)
	return value
}
