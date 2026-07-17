package mediasync

import (
	"context"
	"fmt"
	"sync"
)

type Capability struct {
	Profile        bool
	Metrics        bool
	ContentMetrics bool
}

func (c Capability) Supports(syncType SyncType) bool {
	switch syncType {
	case SyncProfile:
		return c.Profile
	case SyncMetrics:
		return c.Metrics
	case SyncContentMetrics:
		return c.ContentMetrics
	case SyncFull:
		return c.Profile || c.Metrics
	default:
		return false
	}
}

type Connector interface {
	PlatformType() string
	Capabilities() Capability
	CollectAccount(context.Context, CollectRequest) (AccountObservation, error)
	CollectContent(context.Context, CollectRequest) (ContentObservation, error)
}

type Registry struct {
	mu         sync.RWMutex
	connectors map[string]Connector
}

func NewRegistry(connectors ...Connector) *Registry {
	registry := &Registry{connectors: map[string]Connector{}}
	for _, connector := range connectors {
		registry.Register(connector)
	}
	return registry
}

func (r *Registry) Register(connector Connector) {
	if r == nil || connector == nil || connector.PlatformType() == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.connectors[connector.PlatformType()] = connector
}

func (r *Registry) Resolve(platformType string, syncType SyncType) (Connector, error) {
	if r == nil {
		return nil, NewError("connector_unavailable", ErrorUnsupported, "media sync connector registry is unavailable", nil)
	}
	r.mu.RLock()
	connector := r.connectors[platformType]
	r.mu.RUnlock()
	if connector == nil || !connector.Capabilities().Supports(syncType) {
		return nil, NewError("sync_unsupported", ErrorUnsupported, fmt.Sprintf("%s does not support %s sync", platformType, syncType), nil)
	}
	return connector, nil
}
