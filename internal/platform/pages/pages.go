package pages

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
)

//go:embed templates/*.html
var pagesFS embed.FS

//go:embed assets
var assetsFS embed.FS

var pageTemplates = template.Must(template.ParseFS(pagesFS, "templates/*.html"))

const pageCSP = "default-src 'none'; style-src 'self'; img-src 'self'; script-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

const AppURL template.URL = "pitaya://"

var pageStrings = map[string]map[string]string{
	"en": {
		"verify.title":        "Confirm your email",
		"verify.message":      "Confirm that this email address belongs to your Pitaya account.",
		"verify.button":       "Confirm email",
		"verify.done.title":   "Email verified",
		"verify.done":         "Thanks. %s is confirmed. You can go back to Pitaya.",
		"change.title":        "Confirm your new email",
		"change.message":      "Confirm the new email address of your Pitaya account.",
		"change.button":       "Confirm new email",
		"change.done.title":   "Email changed",
		"change.done":         "%s is now the email of your Pitaya account. Use it the next time you sign in.",
		"change.taken":        "This email can't be used. Try another one.",
		"reset.done.title":    "Password changed",
		"reset.done":          "Your password was updated. Other devices were signed out to keep your account safe.",
		"reset.done.fine":     "Wasn't you? Reset your password again right away.",
		"reset.invalid.title": "Password too short",
		"reset.invalid":       "The password must have at least 8 characters.",
		"expired.title":       "This link has expired",
		"expired.app":         "Reset codes are valid for a short time to keep your account safe. Request a new one from Settings → Account in Pitaya.",
		"invite.title":        "%s invited you to a vault",
		"invite.members":      "%d members · You'll join as %s",
		"invite.member":       "%d member · You'll join as %s",
		"invite.accept":       "Accept invite",
		"invite.decline":      "Decline",
		"invite.fine":         "Invite expires %s. You accept it in the Pitaya app.",
		"invite.declined":     "Invite declined",
		"invite.declined.msg": "You can ask %s for a new invite any time.",
		"invite.unusable":     "This invite can't be used",
		"invite.invalid":      "This invite link is not valid. It may have been cancelled or replaced by a newer invite.",
		"invite.expired":      "This invite has expired. Ask for a new invite.",
		"invite.used":         "This invite was already accepted. Open Pitaya to see the vault.",
		"invite.team.title":   "%s invited you to a team",
		"invite.team.vaults":  "You will also get access to: %s",
		"invite.team.more":    "You will also get access to: %s and %d more",
		"invite.team.used":    "This invite was already accepted. Open Pitaya to see the team.",
		"share.unavailable":   "This note is unavailable",
		"share.invalid":       "This note is no longer shared, or the link has expired.",
		"open.pitaya":         "Open Pitaya",
		"error.title":         "Something went wrong",
		"error.message":       "Try again in a few minutes.",
		"role.owner":          "Owner",
		"role.admin":          "Admin",
		"role.editor":         "Editor",
		"role.viewer":         "Viewer",
		"role.member":         "Member",
		"role.guest":          "Guest",

		"help.title":             "Pitaya didn't open?",
		"help.install":           "Install Pitaya on this device, then come back to this page and accept the invite.",
		"help.paste.invite":      "If you already have it, copy this link and paste it in Pitaya, in Settings → Vaults → Invitation Link.",
		"help.paste.team-invite": "If you already have it, copy this link and paste it in Pitaya, in Settings → Create or Join → Invitation Link.",
		"help.link":              "Invite link",
		"help.copy":              "Copy link",
		"help.copied":            "Copied",
		"help.preview":           "Open in a test build of Pitaya",
	},
	"pt-BR": {
		"verify.title":        "Confirme seu e-mail",
		"verify.message":      "Confirme que este endereço de e-mail pertence à sua conta no Pitaya.",
		"verify.button":       "Confirmar e-mail",
		"verify.done.title":   "E-mail verificado",
		"verify.done":         "Obrigado. %s está confirmado. Você já pode voltar ao Pitaya.",
		"change.title":        "Confirme seu novo e-mail",
		"change.message":      "Confirme o novo endereço de e-mail da sua conta no Pitaya.",
		"change.button":       "Confirmar novo e-mail",
		"change.done.title":   "E-mail alterado",
		"change.done":         "%s agora é o e-mail da sua conta no Pitaya. Use-o no próximo login.",
		"change.taken":        "Não é possível usar este e-mail. Tente outro.",
		"reset.done.title":    "Senha alterada",
		"reset.done":          "Sua senha foi atualizada. Os outros dispositivos foram desconectados para manter sua conta segura.",
		"reset.done.fine":     "Não foi você? Redefina sua senha novamente agora.",
		"reset.invalid.title": "Senha muito curta",
		"reset.invalid":       "A senha precisa ter pelo menos 8 caracteres.",
		"expired.title":       "Este link expirou",
		"expired.app":         "Os códigos valem por pouco tempo para manter sua conta segura. Peça um novo em Configurações → Conta no Pitaya.",
		"invite.title":        "%s convidou você para um vault",
		"invite.members":      "%d membros · Você vai entrar como %s",
		"invite.member":       "%d membro · Você vai entrar como %s",
		"invite.accept":       "Aceitar convite",
		"invite.decline":      "Recusar",
		"invite.fine":         "O convite expira em %s. Você aceita no app do Pitaya.",
		"invite.declined":     "Convite recusado",
		"invite.declined.msg": "Você pode pedir um novo convite para %s quando quiser.",
		"invite.unusable":     "Este convite não pode ser usado",
		"invite.invalid":      "Este link de convite não é válido. Ele pode ter sido cancelado ou substituído por um convite mais novo.",
		"invite.expired":      "Este convite expirou. Peça um novo convite.",
		"invite.used":         "Este convite já foi aceito. Abra o Pitaya para ver o vault.",
		"invite.team.title":   "%s convidou você para um time",
		"invite.team.vaults":  "Você também terá acesso a: %s",
		"invite.team.more":    "Você também terá acesso a: %s e mais %d",
		"invite.team.used":    "Este convite já foi aceito. Abra o Pitaya para ver o time.",
		"share.unavailable":   "Esta nota não está disponível",
		"share.invalid":       "Esta nota não está mais compartilhada ou o link expirou.",
		"open.pitaya":         "Abrir o Pitaya",
		"error.title":         "Algo deu errado",
		"error.message":       "Tente novamente em alguns minutos.",
		"role.owner":          "Proprietário",
		"role.admin":          "Admin",
		"role.editor":         "Editor",
		"role.viewer":         "Leitor",
		"role.member":         "Membro",
		"role.guest":          "Convidado",

		"help.title":             "O Pitaya não abriu?",
		"help.install":           "Instale o Pitaya neste dispositivo, depois volte a esta página e aceite o convite.",
		"help.paste.invite":      "Se você já tem o app, copie este link e cole no Pitaya, em Settings → Vaults → Invitation Link.",
		"help.paste.team-invite": "Se você já tem o app, copie este link e cole no Pitaya, em Settings → Create or Join → Invitation Link.",
		"help.link":              "Link do convite",
		"help.copy":              "Copiar link",
		"help.copied":            "Copiado",
		"help.preview":           "Abrir em uma versão de teste do Pitaya",
	},
}

type Action struct {
	Label    string
	URL      template.URL
	Post     string
	Style    string
	KeepHash bool
}

type Vault struct {
	Name   string
	Detail string
}

type Data struct {
	Lang      string
	Icon      string
	Tone      string
	Title     string
	Detail    string
	Message   string
	Fine      string
	Token     string
	Actions   []Action
	Vault     *Vault
	Help      *AppHelp
	Code      string
	CodeLabel string
}

func Locale(r *http.Request) string {
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "pt") {
		return "pt-BR"
	}
	return "en"
}

func Text(locale, key string) string {
	return pageStrings[locale][key]
}

func (d Data) Text(key string) string {
	return Text(d.Lang, key)
}

func Textf(locale, key string, args ...any) string {
	return fmt.Sprintf(pageStrings[locale][key], args...)
}

func Role(locale, role string) string {
	if label := pageStrings[locale]["role."+role]; label != "" {
		return label
	}
	return role
}

func Date(locale string, t time.Time) string {
	if locale == "pt-BR" {
		return t.UTC().Format("02/01/2006")
	}
	return t.UTC().Format("Jan 2, 2006")
}

func OpenPitaya(locale string) Action {
	return Action{Label: Text(locale, "open.pitaya"), URL: AppURL, Style: "primary"}
}

func Render(w http.ResponseWriter, status int, data Data) {
	setPageHeaders(w, pageCSP)
	w.WriteHeader(status)
	if err := pageTemplates.ExecuteTemplate(w, "card", data); err != nil {
		log.Error().Err(err).Str("page", data.Title).Msg("failed to render page")
	}
}

func setPageHeaders(w http.ResponseWriter, csp string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", csp)
}

func Notice(w http.ResponseWriter, r *http.Request, status int, titleKey, messageKey string) {
	locale := Locale(r)
	Render(w, status, Data{
		Lang:    locale,
		Icon:    "clock",
		Tone:    "warn",
		Title:   Text(locale, titleKey),
		Message: Text(locale, messageKey),
	})
}

func Error(w http.ResponseWriter, r *http.Request) {
	locale := Locale(r)
	Render(w, http.StatusInternalServerError, Data{
		Lang:    locale,
		Icon:    "alert",
		Tone:    "warn",
		Title:   Text(locale, "error.title"),
		Message: Text(locale, "error.message"),
	})
}

func Assets() http.Handler {
	assets, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		panic(err)
	}
	files := http.StripPrefix("/assets/v1/", http.FileServerFS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		switch name := strings.TrimPrefix(r.URL.Path, "/assets/v1/"); name {
		case signInWasm, identityWasm:
			serveWasm(w, assets, name)
			return
		case signInWorker, identityWorker:
			w.Header().Set("Content-Security-Policy", workerCSP)
		}
		files.ServeHTTP(w, r)
	})
}

func serveWasm(w http.ResponseWriter, assets fs.FS, name string) {
	compressed, err := fs.ReadFile(assets, name+".gz")
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/wasm")
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("Content-Length", strconv.Itoa(len(compressed)))
	_, _ = w.Write(compressed)
}
