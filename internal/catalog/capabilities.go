package catalog

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

type modelCapabilities struct {
	thinking    *pluginapi.ThinkingSupport
	toolCalling bool
}

// nativeReasoning is the current OpenCode Go capabilities.reasoning object:
//
//	{"supported":true,"effort":["low","high","max"],"toggle":true,
//	 "budget":{"min":1024,"max":262144}}
//
// Every member is optional. Unknown members (default, effort_updates, ...)
// are ignored.
type nativeReasoning struct {
	Supported *bool    `json:"supported"`
	Effort    []string `json:"effort"`
	Toggle    *bool    `json:"toggle"`
	Budget    *struct {
		Min, Max any
	} `json:"budget"`
}

// nativeCapabilities resolves thinking support and tool calling. A valid
// native capabilities.reasoning object takes precedence over the legacy
// top-level thinking object, which remains the fallback, mirroring how
// nativeMetadata treats limits.
//
// Only an explicit object is read. The older boolean spellings
// ("reasoning":true, "tool_call":true) carry no levels or budget, so they
// do not synthesize thinking support. A reasoning object that declares
// supported:false yields no thinking support even when the legacy object is
// present: the native catalog is authoritative when it speaks.
//
// Mapping onto pluginapi.ThinkingSupport (what the host model registry and
// the adapters' effort translation read):
//
//	effort          -> Levels (trimmed, lowercased, deduplicated, in order)
//	toggle | "none" -> ZeroAllowed (reasoning can be switched off)
//	budget.min/max  -> Min/Max (positive integers, Min <= Max)
//
// DynamicAllowed has no native signal and stays false.
func nativeCapabilities(e rawModel) (modelCapabilities, []string) {
	var out modelCapabilities
	var warns []string
	legacy := func() *pluginapi.ThinkingSupport { return normalizeThinking(e.Thinking) }

	if len(e.Capabilities) == 0 || string(e.Capabilities) == "null" {
		out.thinking = legacy()
		return out, nil
	}
	var caps struct {
		Reasoning json.RawMessage `json:"reasoning"`
		Tools     json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(e.Capabilities, &caps); err != nil {
		warns = append(warns, fmt.Sprintf("model %q: ignoring malformed capabilities metadata", e.ID))
		out.thinking = legacy()
		return out, warns
	}

	if isJSONObject(caps.Tools) {
		var tools struct {
			Supported *bool `json:"supported"`
		}
		if err := json.Unmarshal(caps.Tools, &tools); err != nil {
			warns = append(warns, fmt.Sprintf("model %q: ignoring malformed capabilities.tools", e.ID))
		} else if tools.Supported != nil {
			out.toolCalling = *tools.Supported
		}
	}

	if !isJSONObject(caps.Reasoning) {
		out.thinking = legacy()
		return out, warns
	}
	var r nativeReasoning
	if err := json.Unmarshal(caps.Reasoning, &r); err != nil {
		warns = append(warns, fmt.Sprintf("model %q: ignoring malformed capabilities.reasoning", e.ID))
		out.thinking = legacy()
		return out, warns
	}
	if r.Supported == nil {
		// An object without the supported flag says nothing definite.
		out.thinking = legacy()
		return out, warns
	}
	if !*r.Supported {
		return out, warns
	}

	t := &pluginapi.ThinkingSupport{Levels: effortLevels(r.Effort)}
	for _, l := range t.Levels {
		if l == "none" {
			t.ZeroAllowed = true
		}
	}
	if r.Toggle != nil && *r.Toggle {
		t.ZeroAllowed = true
	}
	if r.Budget != nil {
		if r.Budget.Max != nil {
			if n, ok := positiveInt(r.Budget.Max); ok && n <= int64(maxInt) {
				t.Max = int(n)
			} else {
				warns = append(warns, fmt.Sprintf("model %q: ignoring invalid capabilities.reasoning.budget.max", e.ID))
			}
		}
		if r.Budget.Min != nil {
			n, ok := positiveInt(r.Budget.Min)
			switch {
			case !ok || n > int64(maxInt):
				warns = append(warns, fmt.Sprintf("model %q: ignoring invalid capabilities.reasoning.budget.min", e.ID))
			case t.Max > 0 && int(n) > t.Max:
				warns = append(warns, fmt.Sprintf("model %q: ignoring capabilities.reasoning.budget.min above budget.max", e.ID))
			default:
				t.Min = int(n)
			}
		}
	}
	out.thinking = t
	return out, warns
}

const maxInt = int(^uint(0) >> 1)

// effortLevels normalizes a declared effort list; nil when nothing usable.
func effortLevels(in []string) []string {
	var out []string
	seen := make(map[string]bool, len(in))
	for _, l := range in {
		l = strings.ToLower(strings.TrimSpace(l))
		if l == "" || seen[l] {
			continue
		}
		seen[l] = true
		out = append(out, l)
	}
	return out
}

func isJSONObject(raw json.RawMessage) bool {
	for _, c := range raw {
		switch c {
		case ' ', '\t', '\n', '\r':
			continue
		case '{':
			return true
		default:
			return false
		}
	}
	return false
}
