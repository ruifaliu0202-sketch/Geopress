package engagement

import (
	"context"
	"sync"
	"time"
)

type Connector interface {
	PlatformType() string
	Supports(Channel) bool
	Reply(context.Context, Conversation, Message) (string, map[string]any, error)
}

type PullRequest struct {
	WorkspaceID    string
	MediaAccountID string
	Channel        Channel
	Checkpoint     string
	Limit          int
}

type PullResult struct {
	Conversations  []ImportConversation
	NextCheckpoint string
	WatermarkAt    *time.Time
}

type IngestionConnector interface {
	PlatformType() string
	SupportsIngestion(Channel) bool
	Pull(context.Context, PullRequest) (PullResult, error)
}

type Registry struct {
	mu         sync.RWMutex
	connectors map[string]Connector
	ingestion  map[string]IngestionConnector
}

func NewRegistry(connectors ...Connector) *Registry {
	registry := &Registry{connectors: map[string]Connector{}, ingestion: map[string]IngestionConnector{}}
	for _, connector := range connectors {
		registry.Register(connector)
	}
	return registry
}

func (r *Registry) RegisterIngestion(connector IngestionConnector) {
	if r == nil || connector == nil || connector.PlatformType() == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ingestion[connector.PlatformType()] = connector
}

func (r *Registry) ResolveIngestion(platformType string, channel Channel) (IngestionConnector, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	connector := r.ingestion[platformType]
	r.mu.RUnlock()
	return connector, connector != nil && connector.SupportsIngestion(channel)
}

func (r *Registry) Register(connector Connector) {
	if r == nil || connector == nil || connector.PlatformType() == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.connectors[connector.PlatformType()] = connector
}

func (r *Registry) Resolve(platformType string, channel Channel) (Connector, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	connector := r.connectors[platformType]
	r.mu.RUnlock()
	return connector, connector != nil && connector.Supports(channel)
}

func NewDefaultRegistry() *Registry {
	// 当前平台尚无经过真实页面/接口观察的互动 connector，生产注册表保持为空。
	return NewRegistry()
}
