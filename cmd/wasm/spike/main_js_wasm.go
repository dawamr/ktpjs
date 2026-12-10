//go:build js && wasm

// THROWAWAY Phase 3 spike entry point (plan Task 1). Minimal Node harness
// probe only; NOT the production wasm adapter. Production entry point stays
// cmd/wasm/main.go. See cmd/wasm/spike/README.md for the keep/throw
// classification and the harness contract.
package main

import (
	"errors"
	"fmt"
	"syscall/js"
)

func runScenario(scenario string) spikeResult {
	switch scenario {
	case "go-fail":
		return spikeResult{Scenario: scenario, OK: false, Error: "forced go-side failure"}
	case "hang":
		select {} // never returns; exercises runner timeout
	}
	if scenario != "success" && scenario != "js-reject" {
		return spikeResult{Scenario: scenario, OK: false, Error: fmt.Sprintf("unknown scenario %q", scenario)}
	}

	runner := js.Global().Get("__ktpFakeRunner")
	if runner.Type() != js.TypeFunction {
		return spikeResult{Scenario: scenario, OK: false, Error: "js: __ktpFakeRunner not installed"}
	}

	input := []interface{}{float32(9), float32(8), float32(7)}
	promise := runner.Invoke(js.ValueOf(input))
	if promise.Type() != js.TypeObject {
		return spikeResult{Scenario: scenario, OK: false, Error: "js: __ktpFakeRunner did not return a Promise-like value"}
	}

	settled := make(chan spikeResult, 1)
	onOK := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		out := args[0]
		got := []float32{}
		if out.Type() == js.TypeObject {
			length := out.Get("length").Int()
			for i := 0; i < length; i++ {
				got = append(got, float32(out.Index(i).Float()))
			}
		}
		want := []float32{1, 2, 3, 4}
		if !equalFloat32(got, want) {
			settled <- spikeResult{Scenario: scenario, OK: false, Error: fmt.Sprintf("echo mismatch: got %v want %v", got, want)}
			return nil
		}
		settled <- spikeResult{Scenario: scenario, OK: true, Output: got}
		return nil
	})
	onErr := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		reason := args[0]
		msg := "js: promise rejected"
		if reason.Type() == js.TypeObject {
			if m := reason.Get("message"); m.Type() == js.TypeString {
				msg = m.String()
			}
		} else if reason.Type() == js.TypeString {
			msg = reason.String()
		}
		settled <- spikeResult{Scenario: scenario, OK: false, Error: msg}
		return nil
	})
	defer onOK.Release()
	defer onErr.Release()
	promise.Call("then", onOK, onErr)

	res := <-settled
	return res
}

func main() {
	scenario := js.Global().Get("__ktpSpikeScenario").String()
	report := js.Global().Get("__ktpSpikeReport")
	if report.Type() != js.TypeFunction {
		panic(errors.New("spike: __ktpSpikeReport not installed by runner"))
	}
	if payload, ok := runBridgeScenario(scenario); ok {
		report.Invoke(js.ValueOf(payload))
		return
	}
	if payload, ok := runLifecycleScenario(scenario); ok {
		report.Invoke(js.ValueOf(payload))
		if scenario == "lifecycle-block" {
			select {} // parked mid-call so the parent can terminate the worker
		}
		return
	}
	if payload, ok := runSafetyScenario(scenario); ok {
		report.Invoke(js.ValueOf(payload))
		return
	}
	if payload, ok := runMemoryScenario(scenario); ok {
		report.Invoke(js.ValueOf(payload))
		return
	}
	res := runScenario(scenario)
	payload := map[string]any{
		"scenario": res.Scenario,
		"ok":       res.OK,
		"error":    res.Error,
	}
	if res.Output != nil {
		out := make([]interface{}, len(res.Output))
		for i, v := range res.Output {
			out[i] = v
		}
		payload["output"] = out
	}
	report.Invoke(js.ValueOf(payload))
}
