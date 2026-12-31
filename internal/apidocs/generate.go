package apidocs

import (
	"context"
	"reflect"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
)

const apiDescription = `HTTP API of Pitaya Sync, the self-hostable sync server for Pitaya vaults.

**Vault encryption.** Note content, deltas, collab updates, shared notes and team templates are encrypted on the client. The server stores and relays opaque ciphertext. A vault is created as ` + "`e2e`" + ` or ` + "`managed`" + `. In ` + "`e2e`" + ` each member gets the vault key sealed to their X25519 public key and the server never sees the plaintext key. In ` + "`managed`" + ` the server generates the vault key, stores it wrapped with ` + "`PITAYA_VAULT_KEY_SECRET`" + `, and returns it to an authenticated member over HTTPS. Teams group people and vaults; joining a team does not open every team vault.

**Authentication.** Authenticated routes need ` + "`Authorization: Bearer <access_token>`" + ` (an HS256 JWT from ` + "`POST /auth/v1/login`" + ` or ` + "`/auth/v1/token/refresh`" + `) and the ` + "`X-Device-ID: <uuid>`" + ` header of the device the token was issued to. A missing or invalid ` + "`X-Device-ID`" + ` is ` + "`400 invalid_input`" + `; a different one is ` + "`401 device_mismatch`" + `. Public routes (health, capabilities, auth, email links, invite and share pages) need neither. The collab WebSocket authenticates with a short-lived ` + "`ticket`" + ` query parameter instead.

**Errors.** Every error, including rate limits, body limits and panics, uses the envelope ` + "`{\"error\": \"message\", \"code\": \"machine_code\", \"details\": ...}`" + `. Branch on ` + "`code`" + `, never on ` + "`error`" + `. Without a specific code the code follows the status: ` + "`400 invalid_input`" + `, ` + "`401 unauthorized`" + `, ` + "`402 subscription_required`" + `, ` + "`403 forbidden`" + `, ` + "`404 not_found`" + `, ` + "`409 already_exists`" + `, ` + "`410 gone`" + `, ` + "`413 file_too_large`" + `, ` + "`429 rate_limited`" + `, ` + "`503 unavailable`" + `, other ` + "`5xx`" + ` ` + "`internal_error`" + `.

**Retry-After.** ` + "`429`" + ` and ` + "`503`" + ` responses caused by a limit carry ` + "`Retry-After`" + ` (seconds) when the server knows how long to wait. Clients should wait at least that long before retrying.

**Optional features.** Collab, avatars, public links, email verification and password reset can be switched off per server (see ` + "`GET /meta/v1/capabilities`" + `). A route whose feature is disabled answers ` + "`404 {\"code\": \"feature_disabled\"}`" + `. Subscription routes and the Stripe webhook only exist when subscriptions are enabled.`

type ErrorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
	Details any    `json:"details,omitempty"`
}

type Registrar func(huma.API)

type Body[T any] struct {
	Body T
}

func Document[I any, O any](api huma.API, op huma.Operation) {
	huma.Register(api, op, func(ctx context.Context, input *I) (*O, error) {
		var out O
		return &out, nil
	})
}

func Op(method, path, id, tag, summary string, secured bool, status int, errors ...int) huma.Operation {
	op := huma.Operation{
		OperationID:   id,
		Method:        method,
		Path:          path,
		Tags:          []string{tag},
		Summary:       summary,
		DefaultStatus: status,
		Errors:        errors,
	}
	if secured {
		op.Security = []map[string][]string{{"bearerAuth": {}, "deviceId": {}}}
	} else {
		op.Security = []map[string][]string{}
	}
	return op
}

func JSONBody(schemaName string) *huma.RequestBody {
	return &huma.RequestBody{
		Required: true,
		Content: map[string]*huma.MediaType{
			"application/json": {Schema: &huma.Schema{Ref: "#/components/schemas/" + schemaName}},
		},
	}
}

func BinaryBody(contentTypes ...string) *huma.RequestBody {
	content := map[string]*huma.MediaType{}
	for _, ct := range contentTypes {
		content[ct] = &huma.MediaType{Schema: &huma.Schema{Type: "string", Format: "binary"}}
	}
	return &huma.RequestBody{Required: true, Content: content}
}

func ContentResponse(description, contentType string, schema *huma.Schema) *huma.Response {
	return &huma.Response{
		Description: description,
		Content: map[string]*huma.MediaType{
			contentType: {Schema: schema},
		},
	}
}

func AddSchema(api huma.API, value any, hint string) {
	api.OpenAPI().Components.Schemas.Schema(reflect.TypeOf(value), true, hint)
}

func Generate(regs ...Registrar) []byte {
	router := chi.NewRouter()
	cfg := huma.DefaultConfig("Pitaya Sync API", "1")
	cfg.OpenAPIPath = ""
	cfg.DocsPath = ""
	cfg.SchemasPath = ""
	cfg.CreateHooks = nil
	cfg.Info.Description = apiDescription
	cfg.Servers = []*huma.Server{{URL: "/"}}
	cfg.Tags = []*huma.Tag{
		{Name: "Health"}, {Name: "Meta"}, {Name: "Auth"}, {Name: "Account"}, {Name: "Devices"},
		{Name: "Subscription"}, {Name: "Teams"}, {Name: "Vaults"}, {Name: "Members"}, {Name: "Access"}, {Name: "Invites"},
		{Name: "Keys"}, {Name: "Files"}, {Name: "Changes"}, {Name: "Realtime"}, {Name: "Collab"},
		{Name: "Shares"}, {Name: "Templates"}, {Name: "Pages"}, {Name: "Webhooks"},
	}
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearerAuth": {
			Type:         "http",
			Scheme:       "bearer",
			BearerFormat: "JWT",
			Description:  "Access token from POST /auth/v1/login or POST /auth/v1/token/refresh.",
		},
		"deviceId": {
			Type:        "apiKey",
			In:          "header",
			Name:        "X-Device-ID",
			Description: "Device uuid the access token was issued to.",
		},
	}
	api := humachi.New(router, cfg)
	for _, reg := range regs {
		reg(api)
	}
	oapi := api.OpenAPI()
	normalizeErrors(oapi)
	body, err := oapi.YAML()
	if err != nil {
		panic(err)
	}
	return body
}

func normalizeErrors(oapi *huma.OpenAPI) {
	registry := oapi.Components.Schemas
	errSchema := registry.Schema(reflect.TypeOf(ErrorResponse{}), true, "ErrorResponse")
	for _, item := range oapi.Paths {
		for _, op := range []*huma.Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete} {
			if op == nil {
				continue
			}
			delete(op.Responses, "422")
			delete(op.Responses, "default")
			for code, resp := range op.Responses {
				status, err := strconv.Atoi(code)
				if err != nil || status < 400 || resp == nil {
					continue
				}
				if resp.Content == nil {
					resp.Content = map[string]*huma.MediaType{}
				}
				resp.Content["application/json"] = &huma.MediaType{Schema: errSchema}
			}
		}
	}
}
