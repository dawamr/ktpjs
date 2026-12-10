// THROWAWAY Phase 3 spike scaffolding tests (native, no syscall/js).
package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSpikeResultJSONContract(t *testing.T) {
	res := spikeResult{Scenario: "success", OK: true, Output: []float32{1, 2, 3, 4}}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"scenario", "ok", "error", "output"} {
		if _, ok := m[key]; !ok {
			t.Errorf("spikeResult JSON missing key %q: %s", key, b)
		}
	}
}

func TestSpikeResultFailureJSON(t *testing.T) {
	res := spikeResult{Scenario: "go-fail", OK: false, Error: "forced go-side failure"}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"ok":false`) {
		t.Errorf("expected ok:false in %s", b)
	}
}
