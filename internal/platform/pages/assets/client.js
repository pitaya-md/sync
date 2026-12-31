export class Failure extends Error {
	constructor(code, answer = {}) {
		super(code)
		this.code = code
		this.answer = answer
	}
}

let deriver = startDeriver()

function startDeriver() {
	const worker = new Worker("/assets/v1/sign-in/worker.js")
	worker.onerror = () => {
		worker.failed = true
	}
	return worker
}

export function deriveAuthKey(password, salt) {
	const worker = !deriver || deriver.failed ? startDeriver() : deriver
	deriver = null
	return new Promise((resolve, reject) => {
		worker.onmessage = ({ data }) => (data ? resolve(data) : reject(new Failure("failed")))
		worker.onerror = () => reject(new Failure("failed"))
		worker.postMessage({ password, salt })
	}).finally(() => worker.terminate())
}

export async function request(method, path, { json, body, type, account, credentials = "omit" } = {}) {
	let response
	try {
		response = await fetch(path, {
			method,
			headers: {
				...((json || type) && { "Content-Type": json ? "application/json" : type }),
				...(account && { "X-Account-ID": account }),
			},
			body: json ? JSON.stringify(json) : body,
			credentials,
			cache: "no-store",
		})
	} catch {
		throw new Failure("offline")
	}
	const answer = await response.json().catch(() => ({}))
	if (!response.ok) throw new Failure(answer.code ?? "failed", answer)
	return answer
}

export const decode = (text) => Uint8Array.from(atob(text), (character) => character.charCodeAt(0))
export const encode = (bytes) => btoa(String.fromCharCode(...bytes))

export async function authKeyFor(email, password) {
	const account = await request("POST", "/auth/v1/prelogin", { json: { email } })
	return account.kdf_version === 0 ? password : deriveAuthKey(password, decode(account.kdf_salt))
}

export const minPasswordLength = 8

export function messagesOf(page) {
	return (code, values = {}) => {
		const known = page.querySelector(`[data-message="${CSS.escape(code)}"]`) ?? page.querySelector('[data-message="failed"]')
		return known.textContent.replace(/\{(\w+)\}/g, (_, name) => values[name] ?? "")
	}
}

export function runIdentity(operation, input) {
	const worker = new Worker("/assets/v1/account/worker.js")
	return new Promise((resolve, reject) => {
		worker.onmessage = ({ data }) => (data.error ? reject(new Failure(data.error)) : resolve(data))
		worker.onerror = () => reject(new Failure("failed"))
		worker.postMessage({ operation, input })
	}).finally(() => worker.terminate())
}

export async function copyKey(form, message) {
	const line = form.querySelector("[data-status]")
	const key = form.querySelector("[data-key]")
	line.textContent = ""
	let copied = false
	try {
		await navigator.clipboard.writeText(key.textContent)
		copied = true
	} catch {
		window.getSelection().selectAllChildren(key)
		copied = document.execCommand("copy")
	}
	line.textContent = message(copied ? "copied" : "copy_failed")
}

export function downloadKey(key, email, message) {
	const text = message("key_file", { email, server: window.location.origin, key })
	const href = URL.createObjectURL(new Blob([text], { type: "text/plain" }))
	Object.assign(document.createElement("a"), { href, download: "pitaya-recovery-key.txt" }).click()
	setTimeout(() => URL.revokeObjectURL(href), 10000)
}
