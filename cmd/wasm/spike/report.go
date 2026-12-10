// THROWAWAY Phase 3 spike scaffolding: shared result shape for the Node
// harness contract. Untagged so native tests can exercise it.
package main

// spikeResult is the structured outcome the Go spike reports to the Node
// runner via the __ktpSpikeReport JS callback.
type spikeResult struct {
	Scenario string    `json:"scenario"`
	OK       bool      `json:"ok"`
	Error    string    `json:"error"`
	Output   []float32 `json:"output"`
}
