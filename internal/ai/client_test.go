package ai

import (
	"strings"
	"testing"

	"github.com/obra/edition/internal/config"
	"github.com/obra/edition/internal/lunaroute"
	"github.com/obra/edition/internal/openrouter"
)

func TestNewClient(t *testing.T) {
	cfg := config.Config{LunaRouteAPIKey: "lunaroute-test", OpenRouterAPIKey: "openrouter-test"}
	client, err := NewClient(cfg, nil)
	if _, ok := client.(*lunaroute.Client); !ok || err != nil {
		t.Fatalf("default client type = %T, err = %v", client, err)
	}
	cfg.AIProvider = config.AIOpenRouter
	client, err = NewClient(cfg, nil)
	if _, ok := client.(*openrouter.Client); !ok || err != nil {
		t.Fatalf("OpenRouter client type = %T, err = %v", client, err)
	}
	cfg.OpenRouterAPIKey = ""
	client, err = NewClient(cfg, nil)
	if client != nil || err == nil || !strings.Contains(err.Error(), "OPENROUTER_API_KEY") {
		t.Fatalf("missing key: client type = %T, err = %v", client, err)
	}
}
