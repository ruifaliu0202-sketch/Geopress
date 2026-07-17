package handler

import (
	"testing"

	"geopress/backend/internal/ai"
)

func TestWorkspaceHandlerStopWorkersIsIdempotent(t *testing.T) {
	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{Provider: ai.ProviderMock}))
	if handler.knowledgeAssetAIWorkerCancel == nil {
		t.Fatal("knowledge worker should be started for handler lifecycle test")
	}
	handler.StopWorkers()
	handler.StopWorkers()
}
