package ai

import (
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestGenerationPlanForUserUsesEffectiveSubscriptionTier(t *testing.T) {
	now := time.Date(2026, time.July, 10, 8, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	config := NewRuntimeConfig(Config{
		Provider: ProviderMock,
		GenerationPipeline: GenerationPipelineSettings{
			Free: GenerationPipelinePlan{InputAnalysis: true},
			VIP:  GenerationPipelinePlan{InputAnalysis: true, ContentPlan: true, QualityCheck: true, RewriteRounds: 2},
		},
	})

	tests := []struct {
		name     string
		user     model.User
		wantTier model.SubscriptionTier
		wantVIP  bool
	}{
		{
			name: "active vip",
			user: model.User{
				SubscriptionTier:      model.SubscriptionTierVIP,
				SubscriptionStatus:    model.SubscriptionStatusActive,
				SubscriptionExpiresAt: &future,
			},
			wantTier: model.SubscriptionTierVIP,
			wantVIP:  true,
		},
		{
			name: "expired vip",
			user: model.User{
				SubscriptionTier:      model.SubscriptionTierVIP,
				SubscriptionStatus:    model.SubscriptionStatusActive,
				SubscriptionExpiresAt: &past,
			},
			wantTier: model.SubscriptionTierFree,
		},
		{
			name: "inactive vip",
			user: model.User{
				SubscriptionTier:   model.SubscriptionTierVIP,
				SubscriptionStatus: model.SubscriptionStatusInactive,
			},
			wantTier: model.SubscriptionTierFree,
		},
		{
			name: "free",
			user: model.User{
				SubscriptionTier:   model.SubscriptionTierFree,
				SubscriptionStatus: model.SubscriptionStatusActive,
			},
			wantTier: model.SubscriptionTierFree,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan := config.GenerationPlanForUser(test.user, now)
			if plan.SubscriptionTier != test.wantTier {
				t.Fatalf("subscription tier = %q, want %q", plan.SubscriptionTier, test.wantTier)
			}
			if plan.Pipeline.QualityCheck != test.wantVIP || (plan.Pipeline.RewriteRounds > 0) != test.wantVIP {
				t.Fatalf("unexpected pipeline for %s: %#v", test.name, plan.Pipeline)
			}
		})
	}
}
