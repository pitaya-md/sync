"use strict"

importScripts("wasm_exec.js")

const go = new Go()
const ready = WebAssembly.instantiateStreaming(fetch("authkey.wasm"), go.importObject).then(({ instance }) => {
	go.run(instance)
})

self.onmessage = async ({ data }) => {
	try {
		await ready
		self.postMessage(self.deriveAuthKey(data.password, data.salt))
	} catch {
		self.postMessage(null)
	}
}
