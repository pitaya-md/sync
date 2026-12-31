package pages

import (
	"fmt"
	"net/http"
	"slices"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/rs/zerolog/log"
)

const (
	signInWasm     = "sign-in/authkey.wasm"
	signInWorker   = "sign-in/worker.js"
	identityWasm   = "account/identity.wasm"
	identityWorker = "account/worker.js"
	signInCSP      = "default-src 'none'; style-src 'self'; img-src 'self'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self'; connect-src 'self'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'"
	workerCSP      = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'self'"
)

var signInStrings = map[string]map[string]string{
	"en": {
		"sign.title":        "Sign in to Pitaya",
		"sign.button":       "Sign in",
		"email":             "Email",
		"name":              "Name",
		"password":          "Password",
		"device":            "To use Pitaya on %s",
		"device.none":       "To use Pitaya on this computer",
		"website":           "To use your account on %s",
		"back":              "Back to sign in",
		"done.title":        "You're signed in",
		"done.message":      "You can go back to Pitaya.",
		"done.button":       "Open Pitaya",
		"done.website":      "You're going back to %s.",
		"done.continue":     "Continue",
		"done.stuck":        "Pitaya didn't open?",
		"done.code":         "Paste this code in Pitaya within 2 minutes",
		"done.warning":      "Paste it only in Pitaya on this computer. Don't send this code to anyone.",
		"noscript":          "This page needs JavaScript, so that your password is protected before anything is sent. Turn it on and reload the page.",
		"invalid.title":     "This sign-in link doesn't work",
		"invalid.message":   "Go back to Pitaya and start signing in again.",
		"error.credentials": "Wrong email or password.",
		"error.attempts":    "Too many attempts. Wait a little and try again.",
		"error.busy":        "The server is busy. Try again in a few seconds.",
		"error.input":       "Check what you typed and try again.",
		"error.offline":     "Couldn't reach the server. Check your connection and try again.",
		"error.failed":      "Something went wrong. Try again, or sign in inside Pitaya.",
	},
	"pt-BR": {
		"sign.title":        "Entrar no Pitaya",
		"sign.button":       "Entrar",
		"email":             "E-mail",
		"name":              "Nome",
		"password":          "Senha",
		"device":            "Para usar o Pitaya em %s",
		"device.none":       "Para usar o Pitaya neste computador",
		"website":           "Para usar sua conta em %s",
		"back":              "Voltar para entrar",
		"done.title":        "Você entrou",
		"done.message":      "Pode voltar ao Pitaya.",
		"done.button":       "Abrir o Pitaya",
		"done.website":      "Você está voltando para %s.",
		"done.continue":     "Continuar",
		"done.stuck":        "O Pitaya não abriu?",
		"done.code":         "Cole este código no Pitaya em até 2 minutos",
		"done.warning":      "Cole só no Pitaya deste computador. Não envie este código a ninguém.",
		"noscript":          "Esta página precisa de JavaScript para proteger sua senha antes de enviar qualquer coisa. Ative-o e recarregue a página.",
		"invalid.title":     "Este link de entrada não funciona",
		"invalid.message":   "Volte ao Pitaya e comece a entrar de novo.",
		"error.credentials": "E-mail ou senha incorretos.",
		"error.attempts":    "Muitas tentativas. Espere um pouco e tente de novo.",
		"error.busy":        "O servidor está ocupado. Tente de novo em alguns segundos.",
		"error.input":       "Confira o que você digitou e tente de novo.",
		"error.offline":     "Não foi possível falar com o servidor. Confira sua conexão e tente de novo.",
		"error.failed":      "Algo deu errado. Tente de novo ou entre dentro do Pitaya.",
	},
}

var signInMessages = []Message{
	{Code: "invalid_credentials", Text: "error.credentials"},
	{Code: "too_many_attempts", Text: "error.attempts"},
	{Code: "rate_limited", Text: "error.attempts"},
	{Code: "server_busy", Text: "error.busy"},
	{Code: "invalid_input", Text: "error.input"},
	{Code: "offline", Text: "error.offline"},
	{Code: "failed", Text: "error.failed"},
}

type Message struct {
	Code string
	Text string
}

type SignIn struct {
	Lang          string
	Host          string
	DeviceName    string
	Website       string
	Request       domain.SignInRequest
	Register      bool
	FirstAccount  bool
	Registration  bool
	PasswordReset bool
	EmailCode     bool
}

func (p SignIn) T(key string) string {
	return sharedText(signInStrings, p.Lang, key)
}

func (p SignIn) View() string {
	switch {
	case p.FirstAccount && p.Registration:
		return "register"
	case !p.Register:
		return "sign-in"
	case p.Registration:
		return "register"
	default:
		return "closed"
	}
}

func (p SignIn) Title() string {
	return p.T(map[string]string{"sign-in": "sign.title", "register": "register.title", "closed": "closed.title"}[p.View()])
}

func (p SignIn) DeviceLine() string {
	if p.Website != "" {
		return fmt.Sprintf(p.T("website"), p.Website)
	}
	if p.DeviceName == "" {
		return p.T("device.none")
	}
	return fmt.Sprintf(p.T("device"), p.DeviceName)
}

func (p SignIn) DoneMessage() string {
	if p.Website != "" {
		return fmt.Sprintf(p.T("done.website"), p.Website)
	}
	return p.T("done.message")
}

func (p SignIn) Messages() []Message {
	messages := make([]Message, len(signInMessages))
	for i, message := range signInMessages {
		messages[i] = Message{Code: message.Code, Text: p.T(message.Text)}
	}
	return slices.Concat(messages, registerMessages[p.Lang], resetMessages[p.Lang])
}

func SupportedLocale(locale string) bool {
	return pageStrings[locale] != nil
}

func RenderSignIn(w http.ResponseWriter, page SignIn) {
	setPageHeaders(w, signInCSP)
	w.WriteHeader(http.StatusOK)
	if err := pageTemplates.ExecuteTemplate(w, "sign-in", page); err != nil {
		log.Error().Err(err).Str("page", "sign-in").Msg("failed to render page")
	}
}

func InvalidSignIn(w http.ResponseWriter, locale string) {
	Render(w, http.StatusBadRequest, Data{
		Lang:    locale,
		Icon:    "alert",
		Tone:    "warn",
		Title:   signInStrings[locale]["invalid.title"],
		Message: signInStrings[locale]["invalid.message"],
	})
}
