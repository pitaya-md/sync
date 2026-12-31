package pages

import (
	"net/http"
	"slices"

	"github.com/rs/zerolog/log"
)

var accountStrings = map[string]map[string]string{
	"en": {
		"title":            "Your account",
		"loading":          "Opening your account",
		"email":            "Email",
		"password":         "Password",
		"sign.title":       "Sign in to your account",
		"sign.message":     "Use the same email and password as in Pitaya.",
		"sign.button":      "Sign in",
		"other.title":      "Switch accounts?",
		"other.message":    "This browser is signed in to another account. Pitaya wants to open:",
		"other.button":     "Switch",
		"other.keep":       "Stay in this one",
		"profile":          "Profile",
		"photo":            "Photo",
		"photo.change":     "Change photo",
		"photo.remove":     "Remove",
		"name":             "Name",
		"save":             "Save",
		"email.change":     "Change email",
		"email.new":        "New email",
		"email.unverified": "This address isn't confirmed yet.",
		"email.resend":     "Send confirmation",
		"email.password":   "Your password",
		"security":         "Security",
		"password.current": "Current password",
		"recovery.use":     "Choose a new password",
		"recovery.create":  "Create key",
		"key.save":         "Start using it",
		"devices":          "Devices",
		"devices.none":     "No device is signed in.",
		"device.current":   "Opened this page",
		"device.rename":    "Rename",
		"device.name":      "Device name",
		"device.out":       "Sign out",
		"plan":             "Plan",
		"plan.storage":     "Storage",
		"plan.vaults":      "Vaults",
		"plan.devices":     "Devices",
		"out.button":       "Sign out of this page",
		"out.fine":         "Pitaya stays signed in on your devices.",
		"delete.button":    "Delete account",
		"delete.title":     "Delete your account",
		"delete.message":   "Your account is deleted at once and cannot be brought back.",
		"delete.shared":    "Choose what happens to what you share",
		"delete.effects":   "What happens",
		"deleted.title":    "Your account was deleted",
		"deleted.message":  "The notes on your devices stay there.",
		"deleted.back":     "Back to the website",
		"noscript":         "This page needs JavaScript, so that your password is protected before anything is sent. Turn it on and reload the page.",
	},
	"pt-BR": {
		"title":            "Sua conta",
		"loading":          "Abrindo sua conta",
		"email":            "E-mail",
		"password":         "Senha",
		"sign.title":       "Entrar na sua conta",
		"sign.message":     "Use o mesmo e-mail e a mesma senha do Pitaya.",
		"sign.button":      "Entrar",
		"other.title":      "Trocar de conta?",
		"other.message":    "Este navegador está em outra conta. O Pitaya quer abrir:",
		"other.button":     "Trocar",
		"other.keep":       "Ficar nesta",
		"profile":          "Perfil",
		"photo":            "Foto",
		"photo.change":     "Trocar foto",
		"photo.remove":     "Remover",
		"name":             "Nome",
		"save":             "Salvar",
		"email.change":     "Trocar e-mail",
		"email.new":        "Novo e-mail",
		"email.unverified": "Este endereço ainda não foi confirmado.",
		"email.resend":     "Enviar confirmação",
		"email.password":   "Sua senha",
		"security":         "Segurança",
		"password.current": "Senha atual",
		"recovery.use":     "Escolher nova senha",
		"recovery.create":  "Criar chave",
		"key.save":         "Começar a usar",
		"devices":          "Dispositivos",
		"devices.none":     "Nenhum dispositivo conectado.",
		"device.current":   "Abriu esta página",
		"device.rename":    "Renomear",
		"device.name":      "Nome do dispositivo",
		"device.out":       "Desconectar",
		"plan":             "Plano",
		"plan.storage":     "Armazenamento",
		"plan.vaults":      "Cofres",
		"plan.devices":     "Dispositivos",
		"out.button":       "Sair desta página",
		"out.fine":         "O Pitaya continua conectado nos seus dispositivos.",
		"delete.button":    "Excluir conta",
		"delete.title":     "Excluir sua conta",
		"delete.message":   "Sua conta é excluída na hora e não pode ser recuperada.",
		"delete.shared":    "Escolha o que acontece com o que você compartilha",
		"delete.effects":   "O que acontece",
		"deleted.title":    "Sua conta foi excluída",
		"deleted.message":  "As notas nos seus dispositivos continuam lá.",
		"deleted.back":     "Voltar ao site",
		"noscript":         "Esta página precisa de JavaScript para proteger sua senha antes de enviar qualquer coisa. Ative-o e recarregue a página.",
	},
}

var accountMessages = map[string][]Message{
	"en": {
		{"invalid_credentials", "Wrong email or password."},
		{"wrong_password", "Wrong password."},
		{"too_many_attempts", "Too many attempts. Wait a little and try again."},
		{"rate_limited", "Too many attempts. Wait a little and try again."},
		{"server_busy", "The server is busy. Try again in a few seconds."},
		{"invalid_input", "Check what you typed and try again."},
		{"email_taken", "This email can't be used. Try another one."},
		{"code_invalid", "The link from Pitaya is no longer valid. Sign in here, or open the page from Pitaya again."},
		{"session_expired", "Your session ended. Sign in again to go on."},
		{"image_invalid", "Choose a JPEG, PNG, GIF or WebP picture."},
		{"image_large", "This picture is too large. Choose one of up to {size}."},
		{"not_found", "That device is no longer there."},
		{"password_changed", "Your password was changed."},
		{"password_warning_opener", "All your other devices will ask for the new password. {device} stays signed in."},
		{"password_warning", "Pitaya will ask for the new password on all your devices."},
		{"password_legacy", "This account comes from an older version. Sign in once in Pitaya to update it, then change the password here."},
		{"recovery_ready", "You have one. It opens your private vaults if you forget the password."},
		{"recovery_missing", "You don't have one yet. Without it, a forgotten password closes your private vaults for good."},
		{"recovery_later", "It is created in Pitaya, with your first private vault."},
		{"recovery_only", "Your private vaults open only with the recovery key. Choose a new password with it to open them with the password again."},
		{"recovery_create", "Create key"},
		{"recovery_replace", "Create a new one"},
		{"recovery_saved", "The new key is in use. The old one no longer works."},
		{"keys_not_set_up", "This account has no private vault yet."},
		{"other_tab", "This browser is now signed in to {email}. The page shows that account."},
		{"offline", "Couldn't reach the server. Check your connection and try again."},
		{"failed", "Something went wrong. Try again."},
		{"saved", "Saved."},
		{"changed", "Your email was changed."},
		{"confirmation_sent", "Open the link we sent to {email}. Your email changes when you confirm it."},
		{"verification_sent", "We sent a link to {email}."},
		{"last_used", "Last used {when}"},
		{"signed_in", "Signed in {when}"},
		{"browser", "Browser"},
		{"this_browser", "This browser"},
		{"device_out", "Sign out {device}?"},
		{"device_out_detail", "Pitaya on that device will ask for your password again. The notes already there stay on it."},
		{"browser_out", "That browser will ask for your password to open the account again."},
		{"session_not_recent", "For your safety, sign in again to manage your password and keys."},
		{"usage", "{used} of {limit}"},
		{"instance_admin", "This account manages the server, so it can't be deleted while other people have an account here."},
		{"ownership_pending", "What you share has changed. Check your choices and try again."},
		{"billing_unavailable", "The payment service didn't answer, so nothing was deleted. Try again in a few minutes."},
		{"people_one", "1 other person"},
		{"people_other", "{count} other people"},
		{"kind_vault", "Vault"},
		{"kind_team", "Team"},
		{"choose", "Choose"},
		{"pass_to", "Pass to {person}"},
		{"delete_shared", "Delete it for everyone"},
		{"nobody_opens", "Nobody else can open it"},
		{"effect_vaults", "Vaults deleted, with their files: {names}."},
		{"effect_teams", "Teams deleted: {names}."},
		{"effect_passed", "Vaults that go to the owner of their team: {names}."},
		{"effect_plan", "Your Dragon plan ends now. There is no automatic refund, and Stripe keeps the record of your payments."},
		{"effect_rest", "The links to your published notes stop working. Your photo, devices, agent accesses, GitHub connection and public page are deleted."},
		{"effect_others", "What you wrote in other people's vaults stays there, under \"Deleted account\"."},
		{"effect_devices", "The notes on your devices stay there, and stop syncing."},
	},
	"pt-BR": {
		{"invalid_credentials", "E-mail ou senha incorretos."},
		{"wrong_password", "Senha incorreta."},
		{"too_many_attempts", "Muitas tentativas. Espere um pouco e tente de novo."},
		{"rate_limited", "Muitas tentativas. Espere um pouco e tente de novo."},
		{"server_busy", "O servidor está ocupado. Tente de novo em alguns segundos."},
		{"invalid_input", "Confira o que você digitou e tente de novo."},
		{"email_taken", "Não é possível usar este e-mail. Tente outro."},
		{"code_invalid", "O link do Pitaya não vale mais. Entre por aqui ou abra a página de novo pelo Pitaya."},
		{"session_expired", "Sua sessão terminou. Entre de novo para continuar."},
		{"image_invalid", "Escolha uma imagem JPEG, PNG, GIF ou WebP."},
		{"image_large", "Esta imagem é grande demais. Escolha uma de até {size}."},
		{"not_found", "Esse dispositivo não está mais na lista."},
		{"password_changed", "Sua senha foi trocada."},
		{"password_warning_opener", "Todos os outros dispositivos vão pedir a senha nova. {device} continua conectado."},
		{"password_warning", "O Pitaya vai pedir a senha nova em todos os seus dispositivos."},
		{"password_legacy", "Esta conta vem de uma versão antiga. Entre uma vez pelo Pitaya para atualizá-la e depois troque a senha aqui."},
		{"recovery_ready", "Você já tem uma. Ela abre seus cofres privados se você esquecer a senha."},
		{"recovery_missing", "Você ainda não tem uma. Sem ela, esquecer a senha fecha seus cofres privados para sempre."},
		{"recovery_later", "Ela é criada no Pitaya, com o seu primeiro cofre privado."},
		{"recovery_only", "Seus cofres privados só abrem com a chave de recuperação. Escolha uma nova senha com ela para voltarem a abrir com a senha."},
		{"recovery_create", "Criar chave"},
		{"recovery_replace", "Criar outra"},
		{"recovery_saved", "A chave nova está valendo. A antiga não serve mais."},
		{"keys_not_set_up", "Esta conta ainda não tem um cofre privado."},
		{"other_tab", "Este navegador agora está na conta {email}. A página mostra essa conta."},
		{"offline", "Não foi possível falar com o servidor. Confira sua conexão e tente de novo."},
		{"failed", "Algo deu errado. Tente de novo."},
		{"saved", "Salvo."},
		{"changed", "Seu e-mail foi trocado."},
		{"confirmation_sent", "Abra o link que enviamos para {email}. O e-mail muda quando você confirmar."},
		{"verification_sent", "Enviamos um link para {email}."},
		{"last_used", "Último uso: {when}"},
		{"signed_in", "Entrou: {when}"},
		{"browser", "Navegador"},
		{"this_browser", "Este navegador"},
		{"device_out", "Desconectar {device}?"},
		{"device_out_detail", "O Pitaya desse dispositivo vai pedir sua senha de novo. As notas que já estão nele continuam lá."},
		{"browser_out", "Esse navegador vai pedir sua senha para abrir a conta de novo."},
		{"session_not_recent", "Por segurança, entre de novo para gerenciar sua senha e suas chaves."},
		{"usage", "{used} de {limit}"},
		{"instance_admin", "Esta conta administra o servidor e não pode ser excluída enquanto outras pessoas tiverem conta aqui."},
		{"ownership_pending", "O que você compartilha mudou. Confira suas escolhas e tente de novo."},
		{"billing_unavailable", "O serviço de pagamento não respondeu, então nada foi excluído. Tente de novo em alguns minutos."},
		{"people_one", "1 outra pessoa"},
		{"people_other", "{count} outras pessoas"},
		{"kind_vault", "Cofre"},
		{"kind_team", "Time"},
		{"choose", "Escolha"},
		{"pass_to", "Passar para {person}"},
		{"delete_shared", "Excluir para todos"},
		{"nobody_opens", "Mais ninguém consegue abrir"},
		{"effect_vaults", "Cofres excluídos, com os arquivos: {names}."},
		{"effect_teams", "Times excluídos: {names}."},
		{"effect_passed", "Cofres que passam para o dono do time: {names}."},
		{"effect_plan", "Seu plano Dragon termina agora. Não há reembolso automático, e o Stripe guarda o registro dos seus pagamentos."},
		{"effect_rest", "Os links das suas notas publicadas deixam de funcionar. Sua foto, dispositivos, acessos de agentes, conexão com o GitHub e página pública são excluídos."},
		{"effect_others", "O que você escreveu nos cofres de outras pessoas continua lá, como \"Deleted account\"."},
		{"effect_devices", "As notas nos seus dispositivos continuam lá e param de sincronizar."},
	},
}

type Account struct {
	Lang           string
	Host           string
	ReturnTo       string
	Avatars        bool
	Verification   bool
	PasswordReset  bool
	FirstAccount   bool
	Registration   bool
	Plan           bool
	AvatarMaxBytes int64
}

func (p Account) T(key string) string {
	return sharedText(accountStrings, p.Lang, key)
}

func (p Account) EmailCode() bool {
	return p.Verification
}

func (p Account) Title() string {
	return p.T("title")
}

func (p Account) Messages() []Message {
	return slices.Concat(accountMessages[p.Lang], registerMessages[p.Lang], resetMessages[p.Lang])
}

func RenderAccount(w http.ResponseWriter, page Account) {
	setPageHeaders(w, signInCSP)
	w.WriteHeader(http.StatusOK)
	if err := pageTemplates.ExecuteTemplate(w, "account", page); err != nil {
		log.Error().Err(err).Str("page", "account").Msg("failed to render page")
	}
}
