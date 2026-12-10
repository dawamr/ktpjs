// Command native is the optional native entry point. Phase 1: a stub that
// prints the engine name and the verification semantics, then exits 0.
// The pipeline itself is not implemented yet; this target exists so the Go
// core stays natively buildable and testable.
package main

import (
	"fmt"
	"os"

	"ktp-ocr/pkg/ktp"
)

func main() {
	fmt.Println("ktp-ocr engine (native)")
	fmt.Printf("result meta.verification is always %q: OCR output is unverified and NIK validation is structural only\n", ktp.VerificationUnverified)
	fmt.Println("pipeline not implemented yet (Phase 1 foundation)")
	os.Exit(0)
}
