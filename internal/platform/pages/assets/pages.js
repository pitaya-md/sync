"use strict"

for (const link of document.querySelectorAll("a[data-keep-hash]")) {
	link.href = link.getAttribute("href") + window.location.hash
}

for (const input of document.querySelectorAll("input[data-select-on-focus]")) {
	input.addEventListener("focus", () => input.select())
}

const appHelp = document.getElementById("app-help")
if (appHelp) {
	const address = document.getElementById("page-address")
	address.value += window.location.hash

	const copy = document.getElementById("copy-address")
	copy.hidden = !navigator.clipboard
	copy.addEventListener("click", async () => {
		try {
			await navigator.clipboard.writeText(address.value)
			copy.textContent = copy.dataset.copied
		} catch {
			address.focus()
		}
	})

	for (const link of document.querySelectorAll("a[data-opens-app]")) {
		link.addEventListener("click", () => setTimeout(() => (appHelp.open = true), 1200))
	}
}
