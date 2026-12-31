package pages

var registerStrings = map[string]map[string]string{
	"en": {
		"sign.link":          "I already have an account",
		"register.title":     "Create your account",
		"register.first":     "Nobody has an account on this server yet. The first account takes care of it.",
		"register.button":    "Create account",
		"register.link":      "Create account",
		"closed.title":       "This server doesn't accept new accounts",
		"closed.message":     "If you already have an account here, you can sign in.",
		"register.hint":      "At least 8 characters. It also opens your notes, so keep it somewhere safe.",
		"email.code.title":   "Confirm your email",
		"email.code.message": "We sent a message to this address. If it has a code, type it here within 15 minutes:",
		"email.code.back":    "Back",
		"email.code.help":    "Nothing there? Look in the spam folder and check the address.",
	},
	"pt-BR": {
		"sign.link":          "Já tenho uma conta",
		"register.title":     "Crie sua conta",
		"register.first":     "Ninguém tem conta neste servidor ainda. A primeira conta cuida dele.",
		"register.button":    "Criar conta",
		"register.link":      "Criar conta",
		"closed.title":       "Este servidor não aceita cadastros",
		"closed.message":     "Se você já tem uma conta aqui, pode entrar.",
		"register.hint":      "Pelo menos 8 caracteres. Ela também abre suas notas, então guarde-a bem.",
		"email.code.title":   "Confirme seu e-mail",
		"email.code.message": "Enviamos uma mensagem para este endereço. Se ela tiver um código, digite-o aqui em até 15 minutos:",
		"email.code.back":    "Voltar",
		"email.code.help":    "Não chegou? Olhe na pasta de spam e confira o endereço.",
	},
}

var registerMessages = map[string][]Message{
	"en": {
		{"user_exists", "There is already an account with this email. Sign in instead."},
		{"registration_closed", "This server doesn't accept new accounts."},
		{"created", "Your account is ready. Type your password to sign in."},
		{"email_code_required", "Confirm your email with the code before creating the account."},
		{"email_code_invalid", "Wrong or expired code. After a few wrong tries, ask for another."},
		{"code_recently_sent", "The last message is less than a minute old. Wait a little before asking for another."},
		{"code_sent_again", "We sent another message. Only the newest code works."},
		{"email_not_sent", "The email couldn't be sent. Check the address and try again."},
	},
	"pt-BR": {
		{"user_exists", "Já existe uma conta com este e-mail. Entre com ela."},
		{"registration_closed", "Este servidor não aceita cadastros."},
		{"created", "Sua conta está pronta. Digite a senha para entrar."},
		{"email_code_required", "Confirme seu e-mail com o código antes de criar a conta."},
		{"email_code_invalid", "Código errado ou vencido. Depois de alguns erros, peça outro."},
		{"code_recently_sent", "A última mensagem tem menos de um minuto. Espere um pouco antes de pedir outra."},
		{"code_sent_again", "Enviamos outra mensagem. Só o código mais novo vale."},
		{"email_not_sent", "Não foi possível enviar o e-mail. Confira o endereço e tente de novo."},
	},
}

func sharedText(own map[string]map[string]string, lang, key string) string {
	for _, texts := range []map[string]map[string]string{own, registerStrings, resetStrings} {
		if text, ok := texts[lang][key]; ok {
			return text
		}
	}
	return ""
}
