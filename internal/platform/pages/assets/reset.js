import { copyKey, decode, deriveAuthKey, downloadKey, encode, Failure, minPasswordLength, request, runIdentity } from "./client.js"

export function setUpReset({ page, show, message, currentEmail, leave, finish }) {
	const find = (selector, root = page) => root.querySelector(selector)
	const all = (selector, root = page) => root.querySelectorAll(selector)
	const form = (name) => find(`[data-reset="${name}"]`)
	const post = (path, json) => request("POST", `/account/v1/password/${path}`, { json })
	let attempt = {}

	function forget() {
		attempt = {}
		for (const each of all("[data-reset]")) each.reset()
		for (const line of all("[data-reset] [data-error], [data-reset] [data-status]")) line.textContent = ""
		if (form("reset-key")) find("[data-key]", form("reset-key")).textContent = ""
	}

	function open(email = attempt.email ?? currentEmail(), error = "") {
		forget()
		const view = show("forgot")
		const field = find("input", view)
		if (field) field.value = email ?? ""
		find("[data-error]", view).textContent = error && message(error)
		field?.focus()
	}

	async function choosePassword(token) {
		const prepared = await post("reset/prepare", { token })
		const canRecover = Boolean(prepared.public_key && prepared.recovery_wrapped_private_key)
		forget()
		attempt = { ...prepared, token, canRecover }
		find("[data-reset-email]").textContent = prepared.email
		find("[data-reset-username]").value = prepared.email
		for (const part of all("[data-with-key]")) part.hidden = !canRecover
		find('[data-field="recoveryKey"]').disabled = !canRecover
		show("new-password")
		find('[data-field="next"]').focus()
	}

	async function save(keys) {
		const { token, email } = attempt
		await post("reset", { token, ...keys })
		forget()
		await finish(email, keys.password)
	}

	const steps = {
		async forgot({ email }) {
			await post("forgot", { email })
			forget()
			attempt.email = email
			show("code")
			find("input", form("code")).focus()
		},
		async code({ code }) {
			const { token } = await post("reset/code", { email: attempt.email, code })
			await choosePassword(token)
		},
		async "new-password"({ next, repeated, recoveryKey }, choice) {
			if (next.length < minPasswordLength) throw new Failure("short")
			if (next !== repeated) throw new Failure("different")
			if (!attempt.has_identity) {
				const salt = crypto.getRandomValues(new Uint8Array(16))
				await save({ password: await deriveAuthKey(next, salt), kdf_salt: encode(salt) })
				return
			}
			if (!attempt.canRecover || choice === "without-key") {
				attempt.password = next
				show("without-key")
				return
			}
			const keys = await runIdentity("recover", {
				publicKey: decode(attempt.public_key),
				recoveryWrappedPrivateKey: decode(attempt.recovery_wrapped_private_key),
				recoveryKey,
				newPassword: next,
			})
			await save({
				password: keys.authKey,
				kdf_salt: encode(keys.salt),
				public_key: attempt.public_key,
				encrypted_private_key: encode(keys.encryptedPrivateKey),
			})
		},
		async "without-key"() {
			attempt.created = await runIdentity("create", { newPassword: attempt.password })
			attempt.password = null
			find("[data-key]", form("reset-key")).textContent = attempt.created.recoveryKey
			show("reset-key")
		},
		async "reset-key"() {
			const { created } = attempt
			await save({
				password: created.authKey,
				kdf_salt: encode(created.salt),
				public_key: encode(created.publicKey),
				encrypted_private_key: encode(created.encryptedPrivateKey),
				recovery_wrapped_private_key: encode(created.recoveryWrappedPrivateKey),
			})
		},
	}

	async function run(step, choice) {
		const fields = {}
		for (const input of all("[data-field]", step)) {
			fields[input.dataset.field] = input.type === "password" ? input.value : input.value.trim()
		}
		find("[data-error]", step).textContent = ""
		const button = find(".primary", step)
		step.inert = true
		button.setAttribute("aria-busy", "true")
		try {
			await steps[step.dataset.reset](fields, choice)
		} catch (failure) {
			if (failure.code === "not_found") open(attempt.email, "link_expired")
			else find("[data-error]", step).textContent = message(failure.code)
		} finally {
			step.inert = false
			button.removeAttribute("aria-busy")
		}
	}

	for (const step of all("[data-reset]")) {
		step.addEventListener("submit", (event) => {
			event.preventDefault()
			run(step, event.submitter?.value)
		})
	}
	for (const button of all("[data-reset-open]")) button.addEventListener("click", () => open())
	for (const button of all("[data-reset-return]")) button.addEventListener("click", () => show("new-password"))
	for (const button of all("[data-reset-leave]")) {
		button.addEventListener("click", () => {
			forget()
			leave()
		})
	}
	find("[data-copy-key]", form("reset-key")).addEventListener("click", () => copyKey(form("reset-key"), message))
	find("[data-download-key]", form("reset-key")).addEventListener("click", () => {
		downloadKey(attempt.created.recoveryKey, attempt.email, message)
	})

	return {
		open,
		async openLink(token) {
			try {
				await choosePassword(token)
			} catch (failure) {
				open("", failure.code === "not_found" ? "link_expired" : failure.code)
			}
		},
	}
}
