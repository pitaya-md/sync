package domain

import "time"

const (
	RegistrationCodeTTL         = 15 * time.Minute
	RegistrationCodeWait        = time.Minute
	RegistrationCodeWindow      = time.Hour
	RegistrationCodeMaxSends    = 5
	RegistrationCodeMaxAttempts = 5
)

type RegistrationCode struct {
	CodeHash string
	Attempts int
}

type RegistrationCodeLimit struct {
	Sends    int
	NextSend time.Duration
	Window   time.Duration
}

func (l RegistrationCodeLimit) SendsSpent() bool {
	return l.Sends >= RegistrationCodeMaxSends && l.Window > 0
}
