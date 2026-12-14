package decision

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	// EngineGemini is the default System 1 decision engine (gemini-decision-1).
	EngineGemini = "gemini-decision-1"
	// EngineHeuristic is the zero-dependency local deterministic engine.
	EngineHeuristic = "heuristic"
	// EngineJev is the reserved plugin name for optional Jev decision plugins.
	EngineJev = "jev"
)

// FactoryConfig configures NewEngine.
type FactoryConfig struct {
	Engine      string
	APIKey      string
	EndpointURL string
	Timeout     time.Duration
}

// PluginFactory constructs an Engine plugin from FactoryConfig.
type PluginFactory func(cfg FactoryConfig) (Engine, error)

var (
	pluginMu sync.RWMutex
	plugins  = map[string]PluginFactory{}
)

// RegisterEngine registers a named decision engine plugin (e.g., "jev").
func RegisterEngine(name string, ctor PluginFactory) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" || ctor == nil {
		return
	}
	pluginMu.Lock()
	defer pluginMu.Unlock()
	plugins[key] = ctor
}

// NewEngine returns a configured System 1 Engine.
// Defaults to gemini-decision-1 when cfg.Engine is empty.
func NewEngine(cfg FactoryConfig) (Engine, error) {
	name := strings.ToLower(strings.TrimSpace(cfg.Engine))
	if name == "" {
		name = EngineGemini
	}

	switch name {
	case EngineGemini:
		return NewGeminiEngine(GeminiConfig{
			APIKey:      cfg.APIKey,
			EndpointURL: cfg.EndpointURL,
			Timeout:     cfg.Timeout,
			Fallback:    &LocalHeuristicEngine{},
		}), nil
	case EngineHeuristic:
		return &LocalHeuristicEngine{}, nil
	default:
		pluginMu.RLock()
		ctor, ok := plugins[name]
		pluginMu.RUnlock()
		if ok {
			return ctor(cfg)
		}
		return nil, fmt.Errorf("unknown decision engine %q (expected %s, %s, or registered plugin such as %s)", cfg.Engine, EngineGemini, EngineHeuristic, EngineJev)
	}
}
