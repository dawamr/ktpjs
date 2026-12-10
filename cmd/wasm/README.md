# cmd/wasm

Browser/WASM adapter entry point. This is the only place `syscall/js` may appear, and only behind the `js && wasm` build tag. It exposes the Go core to JavaScript. Not imported by native code. (Filled in Phase 3.)
