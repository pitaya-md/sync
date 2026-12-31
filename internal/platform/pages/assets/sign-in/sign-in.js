import { authKeyFor, Failure, messagesOf, request } from "../client.js"
import { setUpRegister } from "../register.js"
import { setUpReset } from "../reset.js"

const page = document.querySelector("[data-sign-in]")
const { return: redirectUri, codeChallenge, state, locale } = page.dataset
const finishedKey = "pitaya.sign-in"
const message = messagesOf(page)

const post = (path, json) => request("POST", path, { json })

function show(name) {
	for (const view of page.querySelectorAll("[data-view]")) {
		view.hidden = view.dataset.view !== name
	}
	const view = page.querySelector(`[data-view="${name}"]`)
	document.title = `${view.querySelector("h1").textContent} · Pitaya`
	const target = [...view.querySelectorAll("input:not([readonly])")].find((input) => !input.value) ?? view.querySelector("h1")
	target.focus()
	return view
}

function keepEmail(from, to) {
	const email = page.querySelector(`[data-view="${from}"] [data-field="email"]`)?.value
	const field = page.querySelector(`[data-view="${to}"] [data-field="email"]`)
	if (email && field) field.value = email
}

function finish(redirectUrl, isNew) {
	if (!redirectUrl.startsWith(`${redirectUri}?`)) throw new Failure("failed")
	const view = show("done")
	view.querySelector("[data-open]").href = redirectUrl
	const code = view.querySelector("[data-code]")
	if (code) code.value = new URLSearchParams(redirectUrl.slice(redirectUri.length)).get("code")
	if (isNew) window.location.assign(redirectUrl)
}

async function authorize(email, password) {
	const answer = await post("/auth/v1/authorize", {
		email,
		password,
		redirect_uri: redirectUri,
		code_challenge: codeChallenge,
		code_challenge_method: "S256",
		state,
	})
	const expires = Date.now() + answer.expires_in * 1000
	try {
		sessionStorage.setItem(finishedKey, JSON.stringify({ state, expires, redirectUrl: answer.redirect_url }))
	} catch {
		console.warn("this browser keeps nothing for the page")
	}
	finish(answer.redirect_url, true)
}

function takeFinished() {
	try {
		const finished = JSON.parse(sessionStorage.getItem(finishedKey))
		if (finished?.state === state && finished.expires > Date.now()) return finished.redirectUrl
		sessionStorage.removeItem(finishedKey)
	} catch {
		return null
	}
	return null
}

const actions = {
	async "sign-in"({ email, password }) {
		await authorize(email, await authKeyFor(email, password))
	},
	...setUpRegister({
		page,
		show,
		message,
		locale,
		async enter(email, key) {
			clearPasswords()
			try {
				await authorize(email, key)
			} catch {
				show("sign-in").querySelector('[data-field="email"]').value = email
				throw new Failure("created")
			}
		},
	}),
}

function clearPasswords() {
	for (const input of page.querySelectorAll('[type="password"]')) input.value = ""
}

async function submit(form, choice) {
	const button = form.querySelector(".primary")
	const fields = {}
	for (const input of form.querySelectorAll("[data-field]")) {
		fields[input.dataset.field] = input.type === "password" ? input.value : input.value.trim()
	}
	if (form.dataset.form === "sign-in") clearPasswords()
	for (const error of page.querySelectorAll("[data-error], [data-status]")) error.textContent = ""
	const buttons = form.querySelectorAll('[type="submit"]')
	for (const each of buttons) each.disabled = true
	button.setAttribute("aria-busy", "true")
	try {
		await actions[form.dataset.form](fields, choice)
	} catch (failure) {
		const view = page.querySelector("[data-view]:not([hidden])")
		view.querySelector("[data-error]").textContent = message(failure.code)
		view.querySelector('[data-field="password"], [data-field="code"]')?.focus()
	} finally {
		fields.password = null
		for (const each of buttons) each.disabled = false
		button.removeAttribute("aria-busy")
	}
}

for (const form of page.querySelectorAll("[data-form]")) {
	form.addEventListener("submit", (event) => {
		event.preventDefault()
		submit(form, event.submitter?.value)
	})
	form.querySelector('[type="submit"]').disabled = false
}

for (const link of page.querySelectorAll("[data-show]")) {
	link.addEventListener("click", () => {
		keepEmail(link.closest("[data-view]").dataset.view, link.dataset.show)
		show(link.dataset.show)
	})
}

setUpReset({
	page,
	show,
	message,
	currentEmail: () => page.querySelector('[data-form="sign-in"] [data-field="email"]').value,
	leave: () => show("sign-in"),
	async finish(email, password) {
		try {
			await authorize(email, password)
		} catch {
			const view = show("sign-in")
			view.querySelector('[data-field="email"]').value = email
			view.querySelector("[data-error]").textContent = message("reset_done")
		}
	},
})

const finished = takeFinished()
if (finished) finish(finished, false)
