"use strict"

importScripts("../sign-in/wasm_exec.js")

const go = new Go()
const ready = WebAssembly.instantiateStreaming(fetch("identity.wasm"), go.importObject).then(({ instance }) => {
	go.run(instance)
})

self.onmessage = async ({ data }) => {
	try {
		await ready
		self.postMessage(self.identityKeys[data.operation](data.input))
	} catch {
		self.postMessage({ error: "failed" })
	}
}
