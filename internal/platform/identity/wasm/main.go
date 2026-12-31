//go:build js && wasm

package main

import (
	"errors"
	"syscall/js"

	"github.com/pitaya-md/sync/internal/platform/identity"
)

func main() {
	js.Global().Set("identityKeys", js.ValueOf(map[string]any{
		"changePassword": operation(func(input js.Value) (map[string]any, error) {
			change, err := identity.ChangePassword(account(input), text(input, "currentPassword"), text(input, "newPassword"))
			output := passwordKeys(change.New)
			output["currentAuthKey"] = change.CurrentAuthKey
			return output, err
		}),
		"replaceRecoveryKey": operation(func(input js.Value) (map[string]any, error) {
			change, err := identity.ReplaceRecoveryKey(account(input), text(input, "currentPassword"))
			output := recoveryKeys(change.New)
			output["currentAuthKey"] = change.CurrentAuthKey
			return output, err
		}),
		"recover": operation(func(input js.Value) (map[string]any, error) {
			keys, err := identity.Recover(account(input), text(input, "recoveryKey"), text(input, "newPassword"))
			return passwordKeys(keys), err
		}),
		"create": operation(func(input js.Value) (map[string]any, error) {
			keys, err := identity.Create(text(input, "newPassword"))
			output := passwordKeys(keys.Password)
			for name, value := range recoveryKeys(keys.Recovery) {
				output[name] = value
			}
			output["publicKey"] = array(keys.PublicKey)
			return output, err
		}),
	}))
	select {}
}

func operation(run func(input js.Value) (map[string]any, error)) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) any {
		output, err := run(args[0])
		if err != nil {
			return map[string]any{"error": errorCode(err)}
		}
		return output
	})
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, identity.ErrWrongPassword):
		return "wrong_password"
	case errors.Is(err, identity.ErrWrongRecoveryKey):
		return "wrong_recovery_key"
	case errors.Is(err, identity.ErrInvalidRecoveryKey):
		return "invalid_recovery_key"
	default:
		return "failed"
	}
}

func account(input js.Value) identity.Account {
	return identity.Account{
		Salt:                      content(input, "salt"),
		PublicKey:                 content(input, "publicKey"),
		EncryptedPrivateKey:       content(input, "encryptedPrivateKey"),
		RecoveryWrappedPrivateKey: content(input, "recoveryWrappedPrivateKey"),
	}
}

func passwordKeys(keys identity.PasswordKeys) map[string]any {
	return map[string]any{
		"authKey":             keys.AuthKey,
		"salt":                array(keys.Salt),
		"encryptedPrivateKey": array(keys.EncryptedPrivateKey),
	}
}

func recoveryKeys(keys identity.RecoveryKeys) map[string]any {
	return map[string]any{
		"recoveryKey":               keys.RecoveryKey,
		"recoveryWrappedPrivateKey": array(keys.RecoveryWrappedPrivateKey),
	}
}

func text(input js.Value, name string) string {
	return input.Get(name).String()
}

func content(input js.Value, name string) []byte {
	value := input.Get(name)
	if value.IsNull() || value.IsUndefined() {
		return nil
	}
	copied := make([]byte, value.Length())
	js.CopyBytesToGo(copied, value)
	return copied
}

func array(value []byte) js.Value {
	copied := js.Global().Get("Uint8Array").New(len(value))
	js.CopyBytesToJS(copied, value)
	return copied
}
