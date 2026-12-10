// Package fakeapi is a test helper: an in-process campaign API plus the
// matching lazyreq workspace fixture, shared by the engine, CLI and MCP tests.
// It is a regular (non _test) package so several test packages can import it.
package fakeapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Token is the secret value tests store in the secretstore for api_token.
const Token = "tok-SECRET"

// CampaignAPI wraps an httptest.Server that mimics a tiny campaign API.
// Its audiences endpoint echoes the received Authorization header in the
// body, so tests can prove the engine masks it.
//
//	api := fakeapi.NewCampaignAPI(t)
//	api.WriteWorkspace(t, root)
type CampaignAPI struct {
	server *httptest.Server
	hits   atomic.Int64
}

// NewCampaignAPI starts the fake API and closes it in t.Cleanup.
// Example: api := fakeapi.NewCampaignAPI(t).
func NewCampaignAPI(t *testing.T) *CampaignAPI {
	t.Helper()
	api := &CampaignAPI{}
	api.server = httptest.NewServer(http.HandlerFunc(api.serve))
	t.Cleanup(api.server.Close)
	return api
}

// URL returns the server root, without a trailing slash.
// Example: api.URL() == "http://127.0.0.1:41234".
func (a *CampaignAPI) URL() string { return a.server.URL }

// Hits counts the requests the server received so far.
// Example: if api.Hits() != 1 { t.Fatal("esperava 1 chamada") }.
func (a *CampaignAPI) Hits() int { return int(a.hits.Load()) }

func (a *CampaignAPI) serve(w http.ResponseWriter, r *http.Request) {
	a.hits.Add(1)
	w.Header().Set("Content-Type", "application/json")
	path := r.URL.Path
	switch {
	case r.Method == http.MethodPost && matchesCampaign(path, "audiences"):
		w.WriteHeader(http.StatusCreated)
		echo, _ := json.Marshal(map[string]string{"id": "aud_1", "auth": r.Header.Get("Authorization")})
		_, _ = w.Write(echo)
	case r.Method == http.MethodGet && matchesCampaign(path, "tags"):
		_, _ = w.Write([]byte("[]"))
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
	}
}

// matchesCampaign reports whether path is /v1/campaigns/<id>/<leaf>.
func matchesCampaign(path, leaf string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return len(parts) == 4 && parts[0] == "v1" && parts[1] == "campaigns" && parts[2] != "" && parts[3] == leaf
}

// WriteWorkspace writes the default "aud" collection under
// <root>/collections/aud/: bearer auth with the secret api_token, envs
// staging (unprotected) and prod (protected: confirm) and the request
// create-audience.
// Example: api.WriteWorkspace(t, t.TempDir()).
func (a *CampaignAPI) WriteWorkspace(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "collections", "aud")
	files := map[string]string{
		"collection.yaml":               a.collectionYAML(),
		"environments/staging.yaml":     "protected: false\n",
		"environments/prod.yaml":        "protected: confirm\n",
		"requests/create-audience.yaml": createAudienceYAML,
	}
	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func (a *CampaignAPI) collectionYAML() string {
	return "base_url: " + a.URL() + "/v1\n" +
		"auth:\n  type: bearer\n  token: \"{{api_token}}\"\n" +
		"vars:\n  api_token:\n    secret: true\n"
}

const createAudienceYAML = `name: Criar audiência
description: Cria audiência numa campanha existente. Requer campaign_id.
method: POST
path: /campaigns/{{campaign_id}}/audiences
body:
  json:
    name: "test-{{$uuid}}"
    type: static
vars:
  campaign_id:
    description: ID de uma campanha existente
    example: "42"
`
