package pages

import (
	"html/template"
	"net/url"
)

type InviteKind string

const (
	VaultInvite InviteKind = "invite"
	TeamInvite  InviteKind = "team-invite"
)

type InviteLink struct {
	Kind      InviteKind
	Token     string
	PublicURL string
}

type AppHelp struct {
	Paste       string
	PageAddress string
	PreviewURL  template.URL
}

func (l InviteLink) Actions(locale string) []Action {
	return []Action{
		{Label: Text(locale, "invite.accept"), URL: l.appURL("pitaya"), Style: "primary", KeepHash: true},
		{Label: Text(locale, "invite.decline"), Post: l.path() + "/decline", Style: "quiet"},
	}
}

func (l InviteLink) Help(locale string) *AppHelp {
	return &AppHelp{
		Paste:       Text(locale, "help.paste."+string(l.Kind)),
		PageAddress: l.PublicURL + l.path(),
		PreviewURL:  l.appURL("pitaya-preview"),
	}
}

func (l InviteLink) path() string {
	return "/" + string(l.Kind) + "/" + url.PathEscape(l.Token)
}

func (l InviteLink) appURL(scheme string) template.URL {
	return template.URL(scheme + ":/" + l.path() + "?server=" + url.QueryEscape(l.PublicURL))
}
