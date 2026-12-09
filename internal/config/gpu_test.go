package config

import (
	"encoding/json"
	"testing"
)

func TestGPURequirement(t *testing.T) {
	cases := []struct {
		name     string
		json     string
		want     GPURequirement
		attachOn bool
		warnOff  bool
	}{
		{"unset", `{}`, GPUNone, false, false},
		{"no gpu key", `{"hostRequirements": {"cpus": 4}}`, GPUNone, false, false},
		{"false", `{"hostRequirements": {"gpu": false}}`, GPUNone, false, false},
		{"true", `{"hostRequirements": {"gpu": true}}`, GPURequired, true, true},
		{"required", `{"hostRequirements": {"gpu": "required"}}`, GPURequired, true, true},
		{"optional", `{"hostRequirements": {"gpu": "optional"}}`, GPUOptional, true, false},
		{"object", `{"hostRequirements": {"gpu": {"cores": 1000, "memory": "8gb"}}}`, GPURequired, true, true},
		{"unknown string", `{"hostRequirements": {"gpu": "maybe"}}`, GPUNone, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var raw map[string]json.RawMessage
			if err := json.Unmarshal([]byte(c.json), &raw); err != nil {
				t.Fatal(err)
			}
			got := ParseGPURequirement(raw)
			if got != c.want {
				t.Fatalf("ParseGPURequirement = %v, want %v", got, c.want)
			}
			if attach, warn := got.AttachGPU(true); attach != c.attachOn || warn {
				t.Errorf("with runtime: attach=%v warn=%v, want attach=%v warn=false", attach, warn, c.attachOn)
			}
			if attach, warn := got.AttachGPU(false); attach || warn != c.warnOff {
				t.Errorf("without runtime: attach=%v warn=%v, want attach=false warn=%v", attach, warn, c.warnOff)
			}
		})
	}
}
