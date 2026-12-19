package plugin

import (
	"reflect"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

// Native capabilities reach the host model registry: reasoning controls as
// Thinking, declared tool support as SupportedParameters ["tools"], and
// UserDefined so the host's thinking layer does not re-validate efforts.
func TestModelsPublishNativeCapabilities(t *testing.T) {
	const catalog = `{"data":[
{"id":"claude-haiku","recommended_api":"messages","capabilities":{
 "reasoning":{"effort":["low","high"],"supported":true,"toggle":true,"budget":{"max":64000}},"tools":{"supported":true}}},
{"id":"embed","recommended_api":"chat-completions","capabilities":{"reasoning":{"supported":false},"tools":{"supported":false}}}
]}`
	m, _ := newTestManager(catalogResponder(true, catalog))
	t.Cleanup(func() { _, _ = m.HandleCall("plugin.shutdown", nil) })
	mustHandle(t, m, "plugin.register", lifecycleRequestBody(testValidYAML))

	var static pluginapi.ModelResponse
	decodeResult(t, mustHandle(t, m, "model.static", nil), &static)
	byID := map[string]pluginapi.ModelInfo{}
	for _, mi := range static.Models {
		byID[mi.ID] = mi
	}
	haiku, embed := byID["opencode-go/claude-haiku"], byID["opencode-go/embed"]
	if !reflect.DeepEqual(haiku.SupportedParameters, []string{"tools"}) {
		t.Errorf("haiku SupportedParameters = %v", haiku.SupportedParameters)
	}
	want := &pluginapi.ThinkingSupport{Max: 64000, ZeroAllowed: true, Levels: []string{"low", "high"}}
	if !reflect.DeepEqual(haiku.Thinking, want) {
		t.Errorf("haiku Thinking = %+v, want %+v", haiku.Thinking, want)
	}
	if !haiku.UserDefined || !embed.UserDefined {
		t.Errorf("models must be published UserDefined so the host passes thinking through")
	}
	if embed.ID == "" || embed.SupportedParameters != nil || embed.Thinking != nil {
		t.Errorf("embed must publish no capabilities: %+v", embed)
	}
}
