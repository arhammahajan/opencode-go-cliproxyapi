package catalog

import (
	"reflect"
	"strings"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

// capabilitiesCatalog mirrors the current OpenCode Go capabilities shapes
// (sanitized from a live /models response), plus malformed and legacy cases.
const capabilitiesCatalog = `{"data":[
{"id":"gpt-luna","recommended_api":"responses","capabilities":{"effort_updates":true,
 "reasoning":{"effort":["none","low","medium","high","xhigh","max"],"supported":true},"tools":{"supported":true}}},
{"id":"claude-haiku","recommended_api":"messages","capabilities":{
 "reasoning":{"effort":["low","medium","high","xhigh","max"],"supported":true,"toggle":true},"tools":{"supported":true}}},
{"id":"qwen-max","recommended_api":"messages","capabilities":{
 "reasoning":{"budget":{"max":262144},"effort":[" Low","medium","low","xhigh"],"supported":true,"toggle":true}}},
{"id":"qwen-flash","recommended_api":"messages","capabilities":{
 "reasoning":{"budget":{},"supported":true}}},
{"id":"kimi","recommended_api":"chat-completions","capabilities":{
 "reasoning":{"default":{"type":"effort","value":"max"},"effort":["max"],"supported":true},"tools":{"supported":true}}},
{"id":"mimo","recommended_api":"chat-completions","capabilities":{"reasoning":{"supported":true}}},
{"id":"embed","recommended_api":"chat-completions","capabilities":{"reasoning":{"supported":false},"tools":{"supported":false}},
 "thinking":{"levels":["high"]}},
{"id":"legacy-only","recommended_api":"chat-completions","thinking":{"levels":["low","high"],"zero_allowed":true}},
{"id":"bool-shape","recommended_api":"chat-completions","capabilities":{"reasoning":true,"tool_call":true},
 "thinking":{"max":4096}},
{"id":"no-flag","recommended_api":"chat-completions","capabilities":{"reasoning":{"effort":["low"]}}},
{"id":"bad-caps","recommended_api":"chat-completions","capabilities":"oops","thinking":{"levels":["medium"]}},
{"id":"bad-reasoning","recommended_api":"chat-completions","capabilities":{"reasoning":{"supported":"yes"},"tools":{"supported":1}}},
{"id":"bad-budget","recommended_api":"messages","capabilities":{"reasoning":{"supported":true,
 "budget":{"min":9000,"max":4096}}}},
{"id":"bad-budget-2","recommended_api":"messages","capabilities":{"reasoning":{"supported":true,
 "budget":{"min":-1,"max":1.5}}}}
]}`

func TestNativeCapabilities(t *testing.T) {
	m := nativeManager(t, capabilitiesCatalog)
	models := m.Models()
	if len(models) != 14 {
		t.Fatalf("every entry must stay routable, got %d (unsupported %+v)", len(models), m.Unsupported())
	}
	for _, tc := range []struct {
		id       string
		thinking *pluginapi.ThinkingSupport
		tools    bool
	}{
		// "none" in the effort list means reasoning can be switched off.
		{"gpt-luna", &pluginapi.ThinkingSupport{ZeroAllowed: true,
			Levels: []string{"none", "low", "medium", "high", "xhigh", "max"}}, true},
		// toggle alone also allows switching reasoning off.
		{"claude-haiku", &pluginapi.ThinkingSupport{ZeroAllowed: true,
			Levels: []string{"low", "medium", "high", "xhigh", "max"}}, true},
		// Levels are normalized; budget.max maps to Max.
		{"qwen-max", &pluginapi.ThinkingSupport{ZeroAllowed: true, Max: 262144,
			Levels: []string{"low", "medium", "xhigh"}}, false},
		// An empty budget object declares nothing.
		{"qwen-flash", &pluginapi.ThinkingSupport{}, false},
		{"kimi", &pluginapi.ThinkingSupport{Levels: []string{"max"}}, true},
		// Supported with no controls still publishes reasoning support.
		{"mimo", &pluginapi.ThinkingSupport{}, false},
		// An explicit supported:false wins over the legacy object.
		{"embed", nil, false},
		// Without native capabilities the legacy object is the fallback.
		{"legacy-only", &pluginapi.ThinkingSupport{ZeroAllowed: true, Levels: []string{"low", "high"}}, false},
		// Boolean spellings carry no controls: legacy stays in charge.
		{"bool-shape", &pluginapi.ThinkingSupport{Max: 4096}, false},
		// A reasoning object without the supported flag is indefinite.
		{"no-flag", nil, false},
		// Malformed metadata falls back to legacy (or nothing).
		{"bad-caps", &pluginapi.ThinkingSupport{Levels: []string{"medium"}}, false},
		{"bad-reasoning", nil, false},
		// Invalid budgets are dropped individually.
		{"bad-budget", &pluginapi.ThinkingSupport{Max: 4096}, false},
		{"bad-budget-2", &pluginapi.ThinkingSupport{}, false},
	} {
		got := findModel(t, models, tc.id)
		if !reflect.DeepEqual(got.Thinking, tc.thinking) {
			t.Errorf("%s: thinking = %+v, want %+v", tc.id, got.Thinking, tc.thinking)
		}
		if got.ToolCalling != tc.tools {
			t.Errorf("%s: tool calling = %v, want %v", tc.id, got.ToolCalling, tc.tools)
		}
	}

	warns := strings.Join(m.Warnings(), "\n")
	for _, want := range []string{
		`model "bad-caps": ignoring malformed capabilities metadata`,
		`model "bad-reasoning": ignoring malformed capabilities.reasoning`,
		`model "bad-reasoning": ignoring malformed capabilities.tools`,
		`model "bad-budget": ignoring capabilities.reasoning.budget.min above budget.max`,
		`model "bad-budget-2": ignoring invalid capabilities.reasoning.budget.max`,
		`model "bad-budget-2": ignoring invalid capabilities.reasoning.budget.min`,
	} {
		if !strings.Contains(warns, want) {
			t.Errorf("missing warning %q in:\n%s", want, warns)
		}
	}
	for _, quiet := range []string{"gpt-luna", "bool-shape", "no-flag", "legacy-only"} {
		if strings.Contains(warns, `"`+quiet+`"`) {
			t.Errorf("%s must not warn:\n%s", quiet, warns)
		}
	}
}

// Seeding rebuilds from raw entries, so capabilities must survive a reseed.
func TestNativeCapabilitiesSurviveSeed(t *testing.T) {
	prev := nativeManager(t, capabilitiesCatalog)
	next := newManager(testCfg(), nil)
	next.SeedFrom(prev)
	got := findModel(t, next.Models(), "claude-haiku")
	if got.Thinking == nil || !got.Thinking.ZeroAllowed || !got.ToolCalling {
		t.Fatalf("capabilities lost across SeedFrom: %+v", got)
	}
}
