//go:build ignore

// Generate the compact region-code table from the owner-approved CSV.
// Usage: go run scripts/generate-wilayah.go [csv-path [output-path]]
package main

import (
	"fmt"
	"os"

	"ktp-ocr/internal/wilayahgen"
)

func main() {
	input, output := "models/wilayah/wilayah.csv", "internal/validation/wilayah_data.go"
	if len(os.Args) > 1 {
		input = os.Args[1]
	}
	if len(os.Args) > 2 {
		output = os.Args[2]
	}
	codes, err := wilayahgen.GenerateWilayahFromCSV(input)
	if err != nil {
		fatal(err)
	}
	data, err := wilayahgen.Render(codes)
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(output, data, 0o644); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
