// Package ai selects the AI client used by Edition's server and commands.
package ai

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/obra/edition/internal/config"
	"github.com/obra/edition/internal/lunaroute"
	"github.com/obra/edition/internal/model"
	"github.com/obra/edition/internal/openrouter"
)

type Client interface {
	model.Embedder
	model.Decider
	model.TextGenerator
}

func NewClient(cfg config.Config, httpClient *http.Client) (Client, error) {
	key, keyEnv := cfg.AIKey()
	switch cfg.AIProvider {
	case "", config.AILunaRoute:
		return lunaroute.NewClient(cfg.LunaRouteBaseURL, key, httpClient), nil
	case config.AIOpenRouter:
		if strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("%s is required", keyEnv)
		}
		return openrouter.NewClient(key, httpClient), nil
	default:
		return nil, fmt.Errorf("unsupported EDITION_AI_PROVIDER")
	}
}
