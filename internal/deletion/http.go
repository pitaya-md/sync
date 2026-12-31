package deletion

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/middleware"
	"github.com/rs/zerolog/log"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

type personResponse struct {
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
}

type sharedResponse struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	People    int              `json:"people"`
	NewOwners []personResponse `json:"new_owners"`
}

type previewResponse struct {
	SharedVaults  []sharedResponse `json:"shared_vaults"`
	SharedTeams   []sharedResponse `json:"shared_teams"`
	DeletedVaults []string         `json:"deleted_vaults"`
	DeletedTeams  []string         `json:"deleted_teams"`
	PassedVaults  []string         `json:"passed_vaults"`
	HasPlan       bool             `json:"has_plan"`
	InstanceAdmin bool             `json:"instance_admin"`
}

type decisionRequest struct {
	ID       string `json:"id"`
	NewOwner string `json:"new_owner,omitempty"`
	Delete   bool   `json:"delete,omitempty"`
}

type deleteRequest struct {
	Password string            `json:"password"`
	Vaults   []decisionRequest `json:"vaults"`
	Teams    []decisionRequest `json:"teams"`
}

func (h *Handler) Preview(w http.ResponseWriter, r *http.Request) {
	summary, err := h.service.Preview(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID)
	if err != nil {
		writeError(w, "account_deletion_preview", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, previewResponse{
		SharedVaults: sharedResponses(summary.SharedVaults), SharedTeams: sharedResponses(summary.SharedTeams),
		DeletedVaults: orEmpty(summary.DeletedVaults), DeletedTeams: orEmpty(summary.DeletedTeams), PassedVaults: orEmpty(summary.PassedVaults),
		HasPlan: summary.HasPlan, InstanceAdmin: summary.InstanceAdmin,
	})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	var req deleteRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	vaults, vaultsValid := readDecisions(req.Vaults)
	teams, teamsValid := readDecisions(req.Teams)
	if !vaultsValid || !teamsValid {
		httpx.WriteErrorWithCode(w, http.StatusBadRequest, "name a new owner or delete, for each vault and team", "invalid_input")
		return
	}
	if err := h.service.Delete(r.Context(), DeleteInput{
		UserID: httpx.ClaimsFromContext(r.Context()).UserID, Password: req.Password, ClientIP: middleware.ClientIPFrom(r),
		Decisions: Decisions{Vaults: vaults, Teams: teams},
	}); err != nil {
		writeError(w, "account_deletion", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func readDecisions(requested []decisionRequest) ([]Decision, bool) {
	decisions := make([]Decision, 0, len(requested))
	for _, item := range requested {
		id, err := uuid.Parse(item.ID)
		if err != nil || item.Delete == (item.NewOwner != "") {
			return nil, false
		}
		decision := Decision{ID: id}
		if !item.Delete {
			if decision.NewOwner, err = uuid.Parse(item.NewOwner); err != nil || decision.NewOwner == uuid.Nil {
				return nil, false
			}
		}
		decisions = append(decisions, decision)
	}
	return decisions, true
}

func sharedResponses(items []Shared) []sharedResponse {
	out := make([]sharedResponse, 0, len(items))
	for _, item := range items {
		people := make([]personResponse, 0, len(item.NewOwners))
		for _, person := range item.NewOwners {
			people = append(people, personResponse{UserID: person.ID.String(), DisplayName: person.Name, Email: person.Email})
		}
		out = append(out, sharedResponse{ID: item.ID.String(), Name: item.Name, People: item.People, NewOwners: people})
	}
	return out
}

func orEmpty(names []string) []string {
	if names == nil {
		return []string{}
	}
	return names
}

func writeError(w http.ResponseWriter, operation string, err error) {
	if httpx.WriteDomainError(w, err) {
		return
	}
	log.Error().Err(err).Str("operation", operation).Msg("account deletion failed")
	httpx.WriteInternalError(w)
}
