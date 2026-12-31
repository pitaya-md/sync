package vault

import "github.com/pitaya-md/sync/internal/platform/vaultkey"

func NewManagedKey() ([]byte, error) {
	return vaultkey.New()
}

func SealManagedKey(secret, plain []byte) ([]byte, error) {
	return vaultkey.Seal(secret, plain)
}

func OpenManagedKey(secret, sealed []byte) ([]byte, error) {
	return vaultkey.Open(secret, sealed)
}
