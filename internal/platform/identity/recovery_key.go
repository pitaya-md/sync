package identity

import (
	"strings"
	"unicode"
)

const (
	recoveryAlphabet  = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	recoveryDigits    = (keySize*8 + 4) / 5
	recoveryGroupSize = 4
	byteOrderMark     = '\ufeff'
	nextLine          = '\u0085'
)

var similarDigits = strings.NewReplacer("I", "1", "L", "1", "O", "0")

func printRecoveryKey(key []byte) string {
	var printed strings.Builder
	var buffer uint32
	bits, written := 0, 0
	push := func(digit uint32) {
		if written > 0 && written%recoveryGroupSize == 0 {
			printed.WriteByte('-')
		}
		printed.WriteByte(recoveryAlphabet[digit&31])
		written++
	}
	for _, value := range key {
		buffer = buffer<<8 | uint32(value)
		bits += 8
		for bits >= 5 {
			bits -= 5
			push(buffer >> bits)
		}
	}
	if bits > 0 {
		push(buffer << (5 - bits))
	}
	return printed.String()
}

func parseRecoveryKey(text string) ([]byte, error) {
	digits := similarDigits.Replace(strings.ToUpper(strings.Map(func(character rune) rune {
		if character == '-' || character == byteOrderMark || (unicode.IsSpace(character) && character != nextLine) {
			return -1
		}
		return character
	}, text)))
	if len(digits) != recoveryDigits {
		return nil, ErrInvalidRecoveryKey
	}
	key := make([]byte, 0, keySize)
	var buffer uint32
	bits := 0
	for _, character := range digits {
		digit := strings.IndexRune(recoveryAlphabet, character)
		if digit < 0 {
			return nil, ErrInvalidRecoveryKey
		}
		buffer = buffer<<5 | uint32(digit)
		bits += 5
		if bits >= 8 {
			bits -= 8
			key = append(key, byte(buffer>>bits))
		}
	}
	return key, nil
}
