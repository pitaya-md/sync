package authkey

import (
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"

	"golang.org/x/crypto/argon2"
)

const (
	info        = "cortex/auth/v1"
	memoryKiB   = 65536
	iterations  = 3
	parallelism = 1
	keySize     = 32
)

func Derive(password string, salt []byte) (string, error) {
	return FromMaster(Master(password, salt))
}

func Master(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, iterations, memoryKiB, parallelism, keySize)
}

func FromMaster(master []byte) (string, error) {
	key, err := hkdf.Key(sha256.New, master, nil, info, keySize)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(key), nil
}
