package plugin

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

// offlineHost fails the first catalog fetches, then serves body.
type offlineHost struct {
	mu       sync.Mutex
	failures int
	fetches  int
	body     string
	path     string
	saveErrs int // auth saves to refuse
	saves    []pluginapi.HostAuthSaveRequest
}

func (h *offlineHost) call(method string, payload []byte) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch method {
	case pluginabi.MethodHostAuthList:
		return hostOK(hostAuthListResponse{Files: []pluginapi.HostAuthFileEntry{
			{Name: "OpenCode-Go.json", Provider: ProviderID, Path: h.path},
			{Name: "other.json", Provider: "codex", Path: h.path},
		}}), nil
	case pluginabi.MethodHostAuthSave:
		var req pluginapi.HostAuthSaveRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		if h.saveErrs > 0 {
			h.saveErrs--
			return nil, errors.New("disk full")
		}
		h.saves = append(h.saves, req)
	case pluginabi.MethodHostHTTPDo:
		h.fetches++
		if h.fetches <= h.failures {
			return nil, errors.New("temporary failure in name resolution")
		}
		return hostOK(pluginapi.HTTPResponse{StatusCode: http.StatusOK, Body: []byte(h.body)}), nil
	}
	return hostOK(map[string]any{}), nil
}

func (h *offlineHost) snapshot() (int, []pluginapi.HostAuthSaveRequest) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.fetches, append([]pluginapi.HostAuthSaveRequest(nil), h.saves...)
}

func startOffline(t *testing.T, failures, saveErrs int) (*Manager, *offlineHost) {
	t.Helper()
	h := &offlineHost{failures: failures, saveErrs: saveErrs, body: testCatalogJSON, path: filepath.Join(t.TempDir(), "OpenCode-Go.json")}
	record := `{"type":"opencode-go","id":"x","label":"Mine","api_key":"sk-recovery-key","disabled":false,"weight":3}`
	if err := os.WriteFile(h.path, []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewManager(NewHostBridge(h.call))
	m.retryMin, m.retryMax = 5*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { _, _ = m.handleShutdown() })
	req, err := json.Marshal(lifecycleRequest{ConfigYAML: []byte("api-keys:\n  - value: sk-recovery-key\ncatalog-url: https://catalog.test/models\n")})
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := m.handleLifecycle(req); err != nil || !hostEnvelopeOK(raw) {
		t.Fatalf("lifecycle: %v %s", err, raw)
	}
	return m, h
}

// A host that starts before its network is up must get the models as soon as
// the catalog is reachable, and must be told to read them.
func TestEmptyCatalogRetriesSoonAndPublishes(t *testing.T) {
	m, h := startOffline(t, 3, 1)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, saves := h.snapshot(); len(saves) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("recovered catalog was never published")
		}
		time.Sleep(2 * time.Millisecond)
	}
	if len(m.mgr.Models()) == 0 {
		t.Fatal("published before the catalog had models")
	}
	time.Sleep(60 * time.Millisecond)
	fetches, saves := h.snapshot()
	// Three failures, one success whose publish failed, one that published.
	if fetches != 5 {
		t.Fatalf("fetches = %d, want 5: fast retries must stop after recovery", fetches)
	}
	if len(saves) != 1 || saves[0].Name != "OpenCode-Go.json" {
		t.Fatalf("saves = %+v, want one for the plugin's own record", saves)
	}
	var got map[string]any
	if err := json.Unmarshal(saves[0].JSON, &got); err != nil {
		t.Fatal(err)
	}
	if got[authCatalogField] == nil || got["api_key"] != "sk-recovery-key" || got["label"] != "Mine" || got["weight"] != 3.0 || got["disabled"] != false {
		t.Fatalf("record fields not preserved: %v", mapKeys(got))
	}
}

func TestHealthyStartDoesNotRewriteAuth(t *testing.T) {
	_, h := startOffline(t, 0, 0)
	time.Sleep(60 * time.Millisecond)
	fetches, saves := h.snapshot()
	if fetches != 1 || len(saves) != 0 {
		t.Fatalf("fetches = %d saves = %d, want 1 and 0", fetches, len(saves))
	}
}
