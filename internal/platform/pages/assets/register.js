import { deriveAuthKey, encode, Failure, minPasswordLength, request } from "./client.js"

export function setUpRegister({ page, show, message, locale, enter }) {
	const codeView = page.querySelector('[data-view="register-code"]')
	let pending = null

	const sendCode = () => request("POST", "/auth/v1/register/code", { json: { email: pending.email, locale } })

	async function create(code) {
		const { email, key, json } = pending
		await request("POST", "/auth/v1/register", { json: { ...json, code } })
		pending = null
		await enter(email, key)
	}

	function askForCode(status = "") {
		codeView.querySelector("form").reset()
		codeView.querySelector("[data-register-email]").textContent = pending.email
		codeView.querySelector("[data-status]").textContent = status
		show("register-code")
		codeView.querySelector("input").focus()
	}

	codeView?.querySelector("[data-register-back]").addEventListener("click", () => {
		pending = null
		show("register")
	})

	return {
		async register({ email, password, name }) {
			if (password.length < minPasswordLength) throw new Failure("short")
			const salt = crypto.getRandomValues(new Uint8Array(16))
			const key = await deriveAuthKey(password, salt)
			pending = { email, key, json: { email, password: key, display_name: name, locale, kdf_salt: encode(salt) } }
			if (!codeView) {
				await create()
				return
			}
			try {
				await sendCode()
			} catch (failure) {
				if (failure.code !== "code_recently_sent") throw failure
				askForCode(message(failure.code))
				return
			}
			askForCode()
		},
		async "register-code"({ code }, choice) {
			if (choice !== "again") {
				await create(code)
				return
			}
			await sendCode()
			askForCode(message("code_sent_again"))
		},
	}
}
