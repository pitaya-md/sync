import { authKeyFor, copyKey, decode, downloadKey, encode, Failure, messagesOf, minPasswordLength, request, runIdentity } from "../client.js"
import { setUpRegister } from "../register.js"
import { setUpReset } from "../reset.js"

const page = document.querySelector("[data-account]")
const { locale, avatarMax, returnTo } = page.dataset
const imageTypes = ["image/jpeg", "image/png", "image/gif", "image/webp"]
const day = 24 * 60 * 60 * 1000
let account = null
let keys = null
let newKey = null
let devices = []
let browsers = []
let selected = null
let pendingCode = null
let wantsDeletion = false
let wantsAccount = "firstAccount" in page.dataset
const message = messagesOf(page)

const find = (selector, root = page) => root.querySelector(selector)
const all = (selector, root = page) => root.querySelectorAll(selector)
const web = (method, path, options) => request(method, `/account/web${path}`, { account: account?.id, ...options, credentials: "same-origin" })

function takeFromAddress() {
	const address = new URL(window.location.href)
	const token = address.searchParams.get("token")
	const fragment = new URLSearchParams(address.hash.slice(1))
	pendingCode = fragment.get("code")
	wantsAccount ||= fragment.has("register")
	wantsDeletion = fragment.has("delete")
	address.searchParams.delete("token")
	if (token || address.hash) window.history.replaceState(null, "", `/account${address.search}`)
	return { token, forgot: fragment.get("forgot") }
}

function write(name, text) {
	for (const target of all(`[data-show-text="${name}"]`)) target.textContent = text
}

function show(name) {
	for (const view of all("[data-view]")) view.hidden = view.dataset.view !== name
	const view = find(`[data-view="${name}"]`)
	const target = [...all("input", view)].find((input) => ["sign-in", "register"].includes(name) && !input.value) ?? find("h1", view)
	target?.focus()
	return view
}

function askToSignIn(reason) {
	closeDialogs()
	const view = show("sign-in")
	const email = find('[data-field="email"]', view)
	if (account && !email.value) email.value = account.email
	if (reason) find("[data-error]", view).textContent = message(reason)
	;[...all("input", view)].find((input) => !input.value)?.focus()
}

function askAgain(failure) {
	askToSignIn(failure.code)
	const email = find('[data-view="sign-in"] [data-field="email"]')
	if (failure.code !== "session_not_recent" || email.value) return
	email.value = failure.answer.email
	find('[data-view="sign-in"] [data-field="password"]').focus()
}

function size(bytes) {
	const units = ["byte", "kilobyte", "megabyte", "gigabyte", "terabyte"]
	const step = bytes < 1 ? 0 : Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
	return new Intl.NumberFormat(locale, { style: "unit", unit: units[step], maximumFractionDigits: 1 }).format(bytes / 1024 ** step)
}

function daysAgo(timestamp) {
	const date = new Date(timestamp)
	const today = new Date()
	const days = Math.round((new Date(date).setHours(0, 0, 0, 0) - today.setHours(0, 0, 0, 0)) / day)
	return days > -30
		? new Intl.RelativeTimeFormat(locale, { numeric: "auto" }).format(Math.min(days, 0), "day")
		: new Intl.DateTimeFormat(locale, { dateStyle: "medium" }).format(date)
}

function drawAccount(next) {
	account = next
	write("name", account.display_name || account.email)
	write("email", account.email)
	const avatar = find("[data-avatar]")
	const picture = account.avatar_url && Object.assign(new Image(), { src: new URL(account.avatar_url, window.location.href).pathname, alt: "" })
	avatar.replaceChildren(picture || [...(account.display_name || account.email)][0].toLocaleUpperCase(locale))
	const removePhoto = find('[data-do="remove-photo"]')
	if (removePhoto) removePhoto.hidden = !account.avatar_url
	for (const input of all("[data-username]")) input.value = account.email
	const name = find("#name")
	name.value = account.display_name
	name.form.querySelector("button").disabled = true
	const verification = find('[data-form="verification"]')
	if (verification) verification.hidden = account.email_verified
}

function keysState() {
	if (keys.kdf_version === 0) return "legacy"
	if (!keys.public_key) return "later"
	if (!keys.encrypted_private_key) return "only"
	return keys.has_recovery ? "ready" : "missing"
}

function drawKeys(next) {
	keys = next
	const state = keysState()
	find("[data-password-detail]").textContent = state === "legacy" ? message("password_legacy") : ""
	find('[data-do="open-password"]').hidden = state === "legacy" || !find('[data-form="password"]').hidden
	find("[data-recovery-detail]").textContent = message(state === "legacy" ? "recovery_later" : `recovery_${state}`)
	find("[data-recover]").hidden = state !== "only"
	const create = find('[data-do="open-recovery"]')
	create.textContent = message(state === "ready" ? "recovery_replace" : "recovery_create")
	create.hidden = !["ready", "missing"].includes(state) || !find('[data-form="recovery"]').hidden
}

function drawDevices() {
	const opener = devices.find((device) => device.is_current)
	find("[data-password-warning]").textContent = opener
		? message("password_warning_opener", { device: opener.device_name })
		: message("password_warning")
	const template = find("[data-device]")
	const rows = [
		...devices.map((device) => ({ ...device, detail: message("last_used", { when: daysAgo(device.last_seen_at) }) })),
		...browsers.map(({ id, browser, created_at: since, is_current: current }) => ({
			id,
			device_name: browser || message("browser"),
			browser: true,
			is_current: current,
			detail: message("signed_in", { when: daysAgo(since) }),
		})),
	]
	find("[data-devices]").replaceChildren(
		...rows.map((device) => {
			const row = template.content.cloneNode(true)
			find("[data-device-name]", row).textContent = device.device_name
			find("[data-device-detail]", row).textContent = device.detail
			find("[data-device-current]", row).hidden = !device.is_current
			if (device.browser) {
				find("[data-device-current]", row).textContent = message("this_browser")
				find('[data-do="rename-device"]', row).hidden = true
			}
			find('[data-do="sign-out-device"]', row).hidden = Boolean(device.is_current)
			for (const button of all("button", row)) button.addEventListener("click", () => openDevice(button.dataset.do, device))
			return row
		}),
	)
	find("[data-devices]").hidden = rows.length === 0
	find("[data-no-devices]").hidden = rows.length > 0
}

function drawPlan(usage) {
	const section = find("[data-plan]")
	section.hidden = false
	const number = new Intl.NumberFormat(locale)
	const share = (used, limit, format) => (limit > 0 ? message("usage", { used: format(used), limit: format(limit) }) : format(used))
	write("plan", usage.plan.charAt(0).toUpperCase() + usage.plan.slice(1))
	write("storage", share(usage.storage_used_bytes, usage.storage_limit_bytes, size))
	write("vaults", share(usage.vaults_owned, usage.vaults_limit, (value) => number.format(value)))
	write("devices", share(usage.devices, usage.devices_limit, (value) => number.format(value)))
}

async function loadDevices(options) {
	const [all, open] = await Promise.all([web("GET", "/devices", options), web("GET", "/sessions", options)])
	devices = all.filter((device) => !device.revoked)
	browsers = open
	drawDevices()
}

function choicesFor(kind, shared) {
	return shared.map((item) => {
		const row = find("[data-shared-item]").content.cloneNode(true)
		const select = find("select", row)
		const choice = (value, text) => Object.assign(document.createElement("option"), { value, textContent: text })
		const kept = find(`select[data-kind="${kind}"][data-id="${item.id}"]`)?.value
		find("b", row).textContent = item.name
		const people = message(item.people === 1 ? "people_one" : "people_other", { count: item.people })
		const facts = [message(`kind_${kind}`), people, ...(item.new_owners.length ? [] : [message("nobody_opens")])]
		find("small", row).textContent = facts.join(" · ")
		Object.assign(select.dataset, { kind, id: item.id })
		select.append(
			choice("", message("choose")),
			...item.new_owners.map((person) =>
				choice(person.user_id, message("pass_to", { person: person.display_name ? `${person.display_name} (${person.email})` : person.email })),
			),
			choice("delete", message("delete_shared")),
		)
		if ([...select.options].some((option) => option.value === kept)) select.value = kept
		return row
	})
}

function drawDeletion(preview) {
	const names = (list) => new Intl.ListFormat(locale).format(list)
	const rows = [...choicesFor("vault", preview.shared_vaults), ...choicesFor("team", preview.shared_teams)]
	find("[data-shared]").hidden = rows.length === 0
	find("[data-shared-items]").replaceChildren(...rows)
	const effects = [
		preview.deleted_vaults.length && message("effect_vaults", { names: names(preview.deleted_vaults) }),
		preview.deleted_teams.length && message("effect_teams", { names: names(preview.deleted_teams) }),
		preview.passed_vaults.length && message("effect_passed", { names: names(preview.passed_vaults) }),
		preview.has_plan && message("effect_plan"),
		message("effect_rest"),
		message("effect_others"),
		message("effect_devices"),
	]
	find("[data-effects]").replaceChildren(
		...effects.filter(Boolean).map((text) => Object.assign(document.createElement("li"), { textContent: text })),
	)
	const form = find('[data-form="deletion"]')
	find("[data-error]", form).textContent = preview.instance_admin ? message("instance_admin") : ""
	find('[type="submit"]', form).disabled = preview.instance_admin
}

async function loadDeletion() {
	const anyone = { account: undefined }
	const [me, preview] = await Promise.all([web("GET", "/me", anyone), web("GET", "/me/deletion", anyone)])
	drawAccount(me)
	drawDeletion(preview)
	show("deletion")
}

async function closeDeletion() {
	wantsDeletion = false
	find('[data-form="deletion"]').reset()
	await start()
}

function decisions(kind) {
	return [...all(`select[data-kind="${kind}"]`)].map(({ dataset, value }) =>
		value === "delete" ? { id: dataset.id, delete: true } : { id: dataset.id, new_owner: value },
	)
}

async function loadHome() {
	if (wantsDeletion) return loadDeletion()
	const previous = account?.id
	const anyone = { account: undefined }
	if (returnTo) {
		await web("GET", "/session", anyone)
		window.location.replace(returnTo)
		return
	}
	const [me, nextKeys, usage] = await Promise.all([
		web("GET", "/me", anyone),
		web("GET", "/me/keys", anyone),
		find("[data-plan]") ? web("GET", "/usage", anyone) : null,
		loadDevices(anyone),
	])
	find("[data-notice]").textContent = ""
	if (previous && previous !== me.id) {
		closeDialogs()
		for (const name of Object.keys(sections)) toggle(name, false)
	}
	const typedName = previous === me.id && find("#name").value !== account.display_name ? find("#name").value : null
	drawAccount(me)
	drawKeys(nextKeys)
	if (typedName !== null) {
		find("#name").value = typedName
		find("#name").form.querySelector("button").disabled = false
	}
	if (usage) drawPlan(usage)
	show("home")
}

async function followOtherTab() {
	await loadHome()
	find("[data-notice]").textContent = message("other_tab", { email: account.email })
}

async function checkSession() {
	if (document.hidden || !account || find('[data-view="home"]').hidden || find("form[inert]")) return
	try {
		await web("GET", "/me")
	} catch (failure) {
		if (failure.code === "other_account") await followOtherTab().catch(() => askToSignIn())
		else if (failure.code === "session_expired") askToSignIn("session_expired")
	}
}

async function openLink(replaceAccount) {
	const code = pendingCode
	try {
		await web("POST", "/session/link", { json: { code, replace_account: replaceAccount } })
	} catch (failure) {
		if (failure.code === "other_account") {
			write("other-email", failure.answer.email)
			show("other")
			return
		}
		pendingCode = null
		throw failure
	}
	pendingCode = null
	await loadHome()
}

async function start() {
	try {
		if (pendingCode) await openLink(false)
		else await loadHome()
	} catch (failure) {
		if (failure.code !== "session_expired") askAgain(failure)
		else if (wantsAccount) show("register")
		else askToSignIn()
	}
}

const signIn = (email, password) => web("POST", "/session", { json: { email, password, remember: Boolean(returnTo) } })

async function withKeys(operation, input) {
	drawKeys(await web("GET", "/me/keys"))
	const content = (text) => (text ? decode(text) : null)
	return runIdentity(operation, {
		salt: content(keys.kdf_salt),
		publicKey: content(keys.public_key),
		encryptedPrivateKey: content(keys.encrypted_private_key),
		...input,
	})
}

async function withPassword(change) {
	try {
		return await change()
	} catch (failure) {
		throw failure.code === "invalid_credentials" ? new Failure("wrong_password") : failure
	}
}

const status = (row, text) => {
	find(`[data-row="${row}"] [data-status]`).textContent = text
}

const actions = {
	async "sign-in"({ email, password }) {
		await signIn(email, await authKeyFor(email, password))
		await loadHome()
	},
	...setUpRegister({
		page,
		show,
		message,
		locale,
		async enter(email, key) {
			wantsAccount = false
			for (const input of all('[data-form="register"] input')) input.value = ""
			try {
				await signIn(email, key)
				await loadHome()
			} catch {
				find('[data-form="sign-in"] [data-field="email"]').value = email
				askToSignIn("created")
			}
		},
	}),
	other: () => openLink(true),
	async name({ name }) {
		drawAccount(await web("PATCH", "/me", { json: { display_name: name } }))
		return message("saved")
	},
	async verification() {
		await web("POST", "/me/email/verification")
		return message("verification_sent", { email: account.email })
	},
	async email({ email, password }) {
		const answer = await withPassword(async () =>
			web("POST", "/me/email", { json: { new_email: email, password: await authKeyFor(account.email, password) } }),
		)
		toggle("email", false)
		if (answer.status === "changed") drawAccount(await web("GET", "/me"))
		status("email", message(answer.status, { email }))
	},
	async password({ password, next, repeated }) {
		if (next.length < minPasswordLength) throw new Failure("short")
		if (next !== repeated) throw new Failure("different")
		const changed = await withKeys("changePassword", { currentPassword: password, newPassword: next })
		await withPassword(() =>
			web("PUT", "/me/password", {
				json: {
					current_password: changed.currentAuthKey,
					new_password: changed.authKey,
					kdf_salt: encode(changed.salt),
					encrypted_private_key: changed.encryptedPrivateKey.length ? encode(changed.encryptedPrivateKey) : null,
				},
			}),
		)
		toggle("password", false)
		status("password", message("password_changed"))
	},
	async recovery({ password }) {
		newKey = await withKeys("replaceRecoveryKey", { currentPassword: password })
		toggle("recovery", false)
		const dialog = find('[data-dialog="new-key"]')
		find("form", dialog).reset()
		find("[data-key]", dialog).textContent = newKey.recoveryKey
		dialog.showModal()
	},
	async "save-key"() {
		drawKeys(
			await withPassword(() =>
				web("PUT", "/me/recovery", {
					json: {
						current_password: newKey.currentAuthKey,
						recovery_wrapped_private_key: encode(newKey.recoveryWrappedPrivateKey),
					},
				}),
			),
		)
		closeDialogs()
		status("recovery", message("recovery_saved"))
	},
	async "rename-device"({ name }) {
		await web("PATCH", `/devices/${selected.id}`, { json: { device_name: name } })
		await loadDevices()
		closeDialogs()
	},
	async "sign-out-device"() {
		await web("DELETE", `/${selected.browser ? "sessions" : "devices"}/${selected.id}`)
		await loadDevices()
		closeDialogs()
	},
	async deletion({ password }) {
		try {
			await withPassword(async () =>
				web("POST", "/me/deletion", {
					json: { password: await authKeyFor(account.email, password), vaults: decisions("vault"), teams: decisions("team") },
				}),
			)
		} catch (failure) {
			if (failure.code === "ownership_pending") drawDeletion(await web("GET", "/me/deletion"))
			throw failure
		}
		wantsDeletion = false
		account = null
		for (const form of all("form")) form.reset()
		show("deleted")
	},
	async "sign-out"() {
		await web("DELETE", "/session")
		for (const name of Object.keys(sections)) toggle(name, false)
		for (const form of all("form")) form.reset()
		account = null
		show("sign-in")
	},
}

function openDevice(action, device) {
	selected = device
	const dialog = find(`[data-dialog="${action}"]`)
	find("[data-error]", dialog).textContent = ""
	const name = find("input", dialog)
	if (name) name.value = device.device_name
	write("device-question", message("device_out", { device: device.device_name }))
	write("device-message", message(device.browser ? "browser_out" : "device_out_detail"))
	dialog.showModal()
}

function closeDialogs() {
	for (const dialog of all("dialog[open]")) dialog.close()
}

const sections = { email: "open-email", password: "open-password", recovery: "open-recovery" }

function toggle(name, open) {
	const form = find(`[data-form="${name}"]`)
	form.hidden = !open
	form.reset()
	for (const input of all("[data-username]", form)) input.value = account?.email ?? ""
	find("[data-error]", form).textContent = ""
	status(name, "")
	const button = find(`[data-do="${sections[name]}"]`)
	button.hidden = open
	if (open) find("input:not([hidden])", form).focus()
	else button.focus()
}

async function setPhoto(form, change) {
	await run(form, async () => {
		await change()
		drawAccount(await web("GET", "/me"))
	})
}

async function uploadPhoto(input) {
	const [file] = input.files
	if (!file) return
	await setPhoto(input.form, async () => {
		if (!imageTypes.includes(file.type)) throw new Failure("image_invalid")
		if (file.size > Number(avatarMax)) throw new Failure("image_large")
		try {
			await web("PUT", "/me/avatar", { body: file, type: file.type })
		} catch (failure) {
			const known = { invalid_input: "image_invalid", file_too_large: "image_large", payload_too_large: "image_large" }
			throw new Failure(known[failure.code] ?? failure.code)
		}
	})
	input.value = ""
}

async function run(form, action, button) {
	for (const line of all("[data-error], [data-status]")) line.textContent = ""
	const focused = document.activeElement
	form.inert = true
	button?.setAttribute("aria-busy", "true")
	try {
		const status = await action()
		if (status) find("[data-status]", form).textContent = status
	} catch (failure) {
		if (["session_expired", "session_not_recent"].includes(failure.code)) askAgain(failure)
		else if (failure.code === "other_account") await followOtherTab().catch(() => askToSignIn())
		else find("[data-error]", form).textContent = message(failure.code, { size: size(Number(avatarMax)) })
	} finally {
		form.inert = false
		button?.removeAttribute("aria-busy")
		if (document.activeElement === document.body) {
			;(focused.disabled || focused.hidden ? find("input:not([hidden])", form) : focused)?.focus()
		}
	}
}

for (const form of all("[data-form]")) {
	if (form.dataset.form === "register") find('[type="submit"]', form).disabled = false
	form.addEventListener("submit", (event) => {
		event.preventDefault()
		const fields = {}
		for (const input of all("[data-field]", form)) {
			fields[input.dataset.field] = input.type === "password" ? input.value : input.value.trim()
			if (input.type === "password" && form.dataset.form !== "register") input.value = ""
		}
		run(form, () => actions[form.dataset.form](fields, event.submitter?.value), find('.primary', form) ?? find('[type="submit"]', form))
	})
}

const clicks = {
	"keep-account": () => {
		pendingCode = null
		start()
	},
	"close-dialog": closeDialogs,
	"open-deletion": (button) => {
		wantsDeletion = true
		run(button.form, loadHome)
	},
	"close-deletion": closeDeletion,
	"remove-photo": (button) => setPhoto(button.form, () => web("DELETE", "/me/avatar")),
}

for (const [name, opener] of Object.entries(sections)) {
	clicks[opener] = () => toggle(name, true)
	clicks[`close-${name}`] = () => toggle(name, false)
}

for (const link of all("[data-show]")) {
	link.addEventListener("click", () => {
		const { show: next } = link.dataset
		const email = find('[data-field="email"]', link.closest("[data-view]"))?.value
		const field = find(`[data-view="${next}"] [data-field="email"]`)
		wantsAccount = next === "register"
		if (email && field) field.value = email
		show(next)
	})
}

for (const [name, action] of Object.entries(clicks)) {
	for (const button of all(`[data-do="${name}"]`)) button.addEventListener("click", () => action(button))
}

find('[data-field="photo"]')?.addEventListener("change", ({ target }) => uploadPhoto(target))
find("#name").addEventListener("input", ({ target }) => {
	const name = target.value.trim()
	target.form.querySelector("button").disabled = !name || name === account.display_name
})

find('[data-dialog="new-key"]').addEventListener("close", ({ target }) => {
	newKey = null
	find("[data-key]", target).textContent = ""
})
const saveKey = find('[data-form="save-key"]')
find("[data-copy-key]", saveKey).addEventListener("click", () => copyKey(saveKey, message))
find("[data-download-key]", saveKey).addEventListener("click", () => downloadKey(newKey.recoveryKey, account.email, message))
document.addEventListener("visibilitychange", checkSession)

const reset = setUpReset({
	page,
	show,
	message,
	currentEmail: () => account?.email ?? find('[data-form="sign-in"] [data-field="email"]').value,
	leave: start,
	async finish(email, password) {
		try {
			await signIn(email, password)
			await loadHome()
			status("password", message("password_changed"))
		} catch {
			account = null
			askToSignIn("reset_done")
			find('[data-form="sign-in"] [data-field="email"]').value = email
		}
	},
})

const { token, forgot } = takeFromAddress()
if (token) reset.openLink(token)
else if (forgot !== null) reset.open(forgot)
else start()
