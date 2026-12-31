package domain

type EmailTrust int

const (
	EmailTrustAccount EmailTrust = iota
	EmailTrustVerified
	EmailTrustNone
)

func (t EmailTrust) Check(user *User) error {
	switch t {
	case EmailTrustNone:
		return ErrFeatureDisabled
	case EmailTrustVerified:
		if user.EmailVerifiedAt == nil {
			return ErrEmailNotVerified
		}
	}
	return nil
}
