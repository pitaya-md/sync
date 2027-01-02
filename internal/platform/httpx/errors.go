package httpx

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/pitaya-md/sync/internal/domain"
)

type domainError struct {
	err     error
	status  int
	code    string
	message string
}

var domainErrors = []domainError{
	{domain.ErrInvalidInput, http.StatusBadRequest, "invalid_input", "invalid input"},
	{domain.ErrNotFound, http.StatusNotFound, "not_found", "not found"},
	{domain.ErrAlreadyExists, http.StatusConflict, "already_exists", "already exists"},
	{domain.ErrConflict, http.StatusConflict, "conflict", "conflict"},
	{domain.ErrInvalidCredentials, http.StatusUnauthorized, "invalid_credentials", "invalid credentials"},
	{domain.ErrVaultAccessDenied, http.StatusForbidden, "vault_access_denied", "vault access denied"},
	{domain.ErrInsufficientRole, http.StatusForbidden, "insufficient_role", "insufficient permissions"},
	{domain.ErrFileTooLarge, http.StatusRequestEntityTooLarge, "file_too_large", "payload too large"},
	{domain.ErrDeltaTooLarge, http.StatusRequestEntityTooLarge, "delta_too_large", "delta too large, upload a snapshot instead"},
	{domain.ErrQuotaExceeded, http.StatusInsufficientStorage, "quota_exceeded", "storage quota exceeded"},
	{domain.ErrStorageFull, http.StatusInsufficientStorage, "storage_full", "the disk of the server is full"},
	{domain.ErrFeatureDisabled, http.StatusNotFound, "feature_disabled", "feature disabled on this server"},
	{domain.ErrCodeInvalid, http.StatusBadRequest, "code_invalid", "sign-in code is invalid or has expired"},
	{domain.ErrKeysExist, http.StatusConflict, "keys_exist", "account keys already exist"},
	{domain.ErrKeysNotSetUp, http.StatusConflict, "keys_not_set_up", "account keys are not set up"},
	{domain.ErrEmailNotVerified, http.StatusForbidden, "email_not_verified", "verify your email address to use email invites"},
	{domain.ErrResetCodeInvalid, http.StatusBadRequest, "reset_code_invalid", "reset code is invalid"},
	{domain.ErrEmailCodeRequired, http.StatusForbidden, "email_code_required", "confirm the email with a code first"},
	{domain.ErrEmailCodeInvalid, http.StatusBadRequest, "email_code_invalid", "code is invalid or has expired"},
	{domain.ErrCodeRecentlySent, http.StatusTooManyRequests, "code_recently_sent", "a code was sent less than a minute ago"},
	{domain.ErrEmailNotSent, http.StatusServiceUnavailable, "email_not_sent", "the email could not be sent"},
	{domain.ErrKeyExists, http.StatusConflict, "key_exists", "a vault key is already granted to this member"},
	{domain.ErrLimitReached, http.StatusForbidden, "limit_reached", "account limit reached"},
	{domain.ErrServerBusy, http.StatusServiceUnavailable, "server_busy", "server is busy, retry shortly"},
	{domain.ErrTooManyAttempts, http.StatusTooManyRequests, "too_many_attempts", "too many attempts, try again later"},
	{domain.ErrCursorExpired, http.StatusGone, "cursor_expired", "cursor is older than the retained history, run a full resync"},
	{domain.ErrInviteExpired, http.StatusGone, "invite_expired", "invite has expired"},
	{domain.ErrDomainNotAllowed, http.StatusForbidden, "domain_not_allowed", "email domain is not allowed in this vault"},
	{domain.ErrPublicLinksDisabled, http.StatusForbidden, "public_links_disabled", "public links are disabled for this vault"},
	{domain.ErrSubscriptionRequired, http.StatusPaymentRequired, "subscription_required", "subscription required"},
	{domain.ErrSubscriptionExpired, http.StatusPaymentRequired, "subscription_expired", "subscription expired"},
	{domain.ErrAlreadySubscribed, http.StatusConflict, "already_subscribed", "already subscribed"},
	{domain.ErrRegistrationClosed, http.StatusForbidden, "registration_closed", "registration is closed"},
	{domain.ErrGroupNameTaken, http.StatusConflict, "group_name_taken", "a group with this name already exists"},
	{domain.ErrGitHubRefused, http.StatusBadRequest, "github_refused", "the GitHub sign-in is invalid or has expired"},
	{domain.ErrGitHubUnavailable, http.StatusServiceUnavailable, "github_unavailable", "GitHub did not answer, retry shortly"},
	{domain.ErrGitHubInUse, http.StatusConflict, "github_in_use", "this GitHub account is connected to another account"},
	{domain.ErrGitHubConnected, http.StatusConflict, "github_connected", "disconnect the current GitHub account first"},
	{domain.ErrGitHubRequired, http.StatusConflict, "github_required", "connect a GitHub account first"},
	{domain.ErrOwnershipPending, http.StatusConflict, "ownership_pending", "choose what happens to every vault and team that you share"},
	{domain.ErrInstanceAdmin, http.StatusConflict, "instance_admin", "the account that manages this server cannot be deleted while others use it"},
	{domain.ErrBillingUnavailable, http.StatusServiceUnavailable, "billing_unavailable", "the payment service did not answer, nothing was deleted"},
	{domain.ErrAgentAccessInvalid, http.StatusUnauthorized, "agent_access_invalid", "agent access invalid"},
	{domain.ErrAgentNotAllowed, http.StatusForbidden, "agent_not_allowed", "agent token is not allowed on this route"},
}

func WriteDomainError(w http.ResponseWriter, err error) bool {
	var maxBytes *http.MaxBytesError
	if errors.As(err, &maxBytes) {
		WriteErrorWithCode(w, http.StatusRequestEntityTooLarge, "request body too large", "file_too_large")
		return true
	}
	for _, known := range domainErrors {
		if errors.Is(err, known.err) {
			if known.status == http.StatusServiceUnavailable {
				w.Header().Set("Retry-After", "5")
			}
			var retry interface{ Wait() time.Duration }
			if errors.As(err, &retry) && retry.Wait() > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Wait().Seconds()))))
			}
			WriteErrorWithCode(w, known.status, known.message, known.code)
			return true
		}
	}
	return false
}

func WriteInternalError(w http.ResponseWriter) {
	WriteErrorWithCode(w, http.StatusInternalServerError, "internal server error", "internal_error")
}
