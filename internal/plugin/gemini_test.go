package plugin

import (
	"strings"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const geminiBody = `{"contents":[{"role":"user","parts":[{"text":"hi","thoughtSignature":"c2ln"}]}]}`

// Gemini requests use the Gemini endpoint and a bearer key whatever route the
// catalog gives the model, and the body is untouched.
func TestExecuteGeminiForAnyRoute(t *testing.T) {
	const reply = `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok","thoughtSignature":"c2ln"}]}}]}`
	for _, model := range []string{"glm-5.3", "minimax-m3", "gpt-5.6-luna"} {
		m, f := newExecManager(t)
		f.responder = wrapWithCatalog(multiRouteCatalog, func(method string, _ []byte) ([]byte, error) {
			if method == pluginabi.MethodHostHTTPDo {
				return hostOK(pluginapi.HTTPResponse{StatusCode: 200, Body: []byte(reply)}), nil
			}
			return hostOK(map[string]any{}), nil
		})
		env := mustExecute(t, m, "opencode-go/"+model, "gemini", []byte(geminiBody))
		if !env.OK {
			t.Fatalf("%s: %+v", model, env.Error)
		}
		calls := f.callsOf(pluginabi.MethodHostHTTPDo)
		wire := decodePayload(t, calls[len(calls)-1])
		if want := "https://opencode.ai/inference/go/google/v1beta/models/" + model + ":generateContent"; wire["url"] != want {
			t.Fatalf("url = %v, want %s", wire["url"], want)
		}
		if got := string(wireBody(t, wire, "body")); got != geminiBody {
			t.Fatalf("body changed: %s", got)
		}
		auth := wire["headers"].(map[string]any)["Authorization"]
		if auth == nil || auth.([]any)[0] != "Bearer "+testKey {
			t.Fatalf("%s: Authorization = %v", model, auth)
		}
	}
}

func TestExecuteStreamGeminiEmitsBareJSON(t *testing.T) {
	m, f := newStreamManager(t, streamScript{upstreamID: "up-g", frames: []string{
		"data: {\"n\":1}\n\nda", "ta: {\"n\":2}\n\n",
	}})
	resp, err := m.HandleCall("executor.execute_stream", execStreamReqBody("opencode-go/glm-5.3", "gemini", []byte(geminiBody), "down-g"))
	if err != nil || !decodeEnv(t, resp).OK {
		t.Fatalf("execute_stream: %v %s", err, resp)
	}
	m.bridge.WaitForInFlight(5 * time.Second)
	var got []string
	for _, e := range f.callsOf(pluginabi.MethodHostStreamEmit) {
		got = append(got, string(wireBody(t, decodePayload(t, e), "payload")))
	}
	if strings.Join(got, "|") != `{"n":1}|{"n":2}` {
		t.Fatalf("chunks = %q", got)
	}
}

// A custom base-url must not send its key to the default Gemini host.
func TestGeminiNeedsExplicitURLWithCustomBase(t *testing.T) {
	m, f := newExecManager(t)
	if _, err := m.HandleCall("plugin.reconfigure", lifecycleRequestBody(testValidYAML+"base-url: https://other.test/v1\n")); err != nil {
		t.Fatal(err)
	}
	before := len(f.callsOf(pluginabi.MethodHostHTTPDo))
	env := mustExecute(t, m, "opencode-go/glm-5.3", "gemini", []byte(geminiBody))
	if env.OK || len(f.callsOf(pluginabi.MethodHostHTTPDo)) != before {
		t.Fatalf("request was sent: %+v", env)
	}
}
