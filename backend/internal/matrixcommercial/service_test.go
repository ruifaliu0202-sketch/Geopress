package matrixcommercial

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func commercialInput(now time.Time, kind EventKind, category string, amount int64, currency string, recognition Recognition, accountID string) EventInput {
	links := []LinkInput{}
	if accountID != "" {
		links = append(links, LinkInput{LinkRole: "lineage", Relationship: "direct", AttributionConfidence: 0.95, TargetType: "media_account", TargetID: accountID})
	}
	return EventInput{Kind: kind, Category: category, AmountMinor: amount, Effect: EffectIncrease, Currency: currency, Recognition: recognition,
		OccurredAt: now, FactStatus: "confirmed", FactConfidence: 0.95, Evidence: map[string]any{"invoice": "verified", "token": "removed"}, Links: links}
}

func TestServiceIdempotencyTenantIsolationAndAppendOnlyCorrections(t *testing.T) {
	now := time.Date(2026, 7, 17, 10, 0, 0, 0, time.UTC)
	store := NewMemoryStore(ReferenceInput{Accounts: []model.MediaAccount{{ID: "a1", WorkspaceID: "w1"}, {ID: "a2", WorkspaceID: "w2"}}})
	service := NewService(store)
	service.now = func() time.Time { return now }
	command := CreateCommand{WorkspaceID: "w1", UserID: "u1", IdempotencyKey: "once", CommandType: "operator_event", SourceType: "operator",
		Events: []EventInput{commercialInput(now, EventRevenue, "commerce_revenue", 20000, "CNY", RecognitionRealized, "a1")}}
	first, replayed, err := service.Create(context.Background(), command)
	if err != nil || replayed || len(first) != 1 || first[0].Evidence["token"] != nil {
		t.Fatalf("first=%#v replayed=%v err=%v", first, replayed, err)
	}
	second, replayed, err := service.Create(context.Background(), command)
	if err != nil || !replayed || second[0].ID != first[0].ID {
		t.Fatalf("second=%#v replayed=%v err=%v", second, replayed, err)
	}
	changed := command
	changed.Events[0].AmountMinor++
	if _, _, err := service.Create(context.Background(), changed); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("changed idempotency err=%v", err)
	}
	cross := command
	cross.IdempotencyKey = "cross"
	cross.Events[0].Links[0].TargetID = "a2"
	if _, _, err := service.Create(context.Background(), cross); !errors.Is(err, ErrReferenceNotFound) {
		t.Fatalf("cross tenant err=%v", err)
	}

	reversal := ReverseCommand{WorkspaceID: "w1", UserID: "u1", IdempotencyKey: "reverse", EventID: first[0].ID, AmountMinor: 5000, Reason: "partial refund", FactConfidence: 1}
	corrected, replayed, err := service.Reverse(context.Background(), reversal)
	if err != nil || replayed || corrected[0].Effect != EffectDecrease || corrected[0].ReversesEventID != first[0].ID {
		t.Fatalf("correction=%#v replayed=%v err=%v", corrected, replayed, err)
	}
	replayedCorrection, replayed, err := service.Reverse(context.Background(), reversal)
	if err != nil || !replayed || replayedCorrection[0].ID != corrected[0].ID {
		t.Fatalf("correction replay=%#v replayed=%v err=%v", replayedCorrection, replayed, err)
	}
	if _, _, err := service.Reverse(context.Background(), ReverseCommand{WorkspaceID: "w1", UserID: "u1", IdempotencyKey: "too-much", EventID: first[0].ID, AmountMinor: 16000, Reason: "invalid", FactConfidence: 1}); !errors.Is(err, ErrCorrectionExceeded) {
		t.Fatalf("correction limit err=%v", err)
	}
	loaded, _, _ := store.Get(context.Background(), "w1", first[0].ID)
	if loaded.AmountMinor != 20000 || loaded.Effect != EffectIncrease {
		t.Fatalf("original mutated: %#v", loaded)
	}
}

func TestSummaryRecognitionCurrencyEvidenceAndMissingRevenue(t *testing.T) {
	now := time.Date(2026, 7, 17, 10, 0, 0, 0, time.UTC)
	store := NewMemoryStore(ReferenceInput{Accounts: []model.MediaAccount{{ID: "a1", WorkspaceID: "w1"}}})
	service := NewService(store)
	service.now = func() time.Time { return now }
	inputs := []EventInput{
		commercialInput(now, EventRevenue, "commerce_revenue", 30000, "CNY", RecognitionRealized, "a1"),
		commercialInput(now, EventCost, "campaign_spend", 10000, "CNY", RecognitionRealized, "a1"),
		commercialInput(now, EventCost, "creator_cost", 5000, "CNY", RecognitionAccrued, "a1"),
		commercialInput(now, EventProxy, "lead_value", 90000, "CNY", RecognitionProxy, "a1"),
		commercialInput(now, EventRevenue, "advertising_revenue", 1000, "USD", RecognitionRealized, "a1"),
	}
	if _, _, err := service.Create(context.Background(), CreateCommand{WorkspaceID: "w1", UserID: "u1", IdempotencyKey: "summary", CommandType: "import", SourceType: "import", Events: inputs}); err != nil {
		t.Fatal(err)
	}
	query := Query{WorkspaceID: "w1", From: now.Add(-time.Hour), To: now.Add(time.Hour), Limit: -1}
	summary, err := service.Summary(context.Background(), query)
	if err != nil || len(summary.Currencies) != 2 || summary.OverallROI.Status != "currency_not_comparable" {
		t.Fatalf("summary=%#v err=%v", summary, err)
	}
	var cny CurrencySummary
	for _, item := range summary.Currencies {
		if item.Currency == "CNY" {
			cny = item
		}
	}
	if cny.Realized.RevenueMinor != 30000 || cny.Realized.CostMinor != 10000 || cny.Accrued.CostMinor != 5000 || cny.Proxy.ProxyMinor != 90000 || cny.ROI.Status != "comparable" || cny.ROI.ROI == nil || *cny.ROI.ROI != 2 {
		t.Fatalf("CNY summary=%#v", cny)
	}

	missingRevenue := BuildSummary([]Event{{ID: "cost", WorkspaceID: "w1", Kind: EventCost, Category: "campaign_spend", AmountMinor: 100, Effect: EffectIncrease, Currency: "CNY", Recognition: RecognitionRealized, FactStatus: "confirmed", FactConfidence: 1,
		Links: []EvidenceLink{{LinkRole: "lineage", Relationship: "direct", AttributionConfidence: 1, TargetType: "media_account", TargetID: "a1"}}}}, query, now)
	if missingRevenue.OverallROI.Status != "missing_realized_revenue" || missingRevenue.OverallROI.ROI != nil {
		t.Fatalf("missing revenue ROI=%#v", missingRevenue.OverallROI)
	}
}

func TestSummaryAppliesAllocationAndDoesNotTruncate(t *testing.T) {
	now := time.Date(2026, 7, 17, 10, 0, 0, 0, time.UTC)
	events := []Event{
		{ID: "r", WorkspaceID: "w1", Kind: EventRevenue, Category: "commerce_revenue", AmountMinor: 20000, Effect: EffectIncrease, Currency: "CNY", Recognition: RecognitionRealized, FactStatus: "confirmed", FactConfidence: 1,
			Links: []EvidenceLink{{LinkRole: "allocation", Relationship: "allocated", AllocationBPS: 5000, AttributionConfidence: 1, TargetType: "campaign", TargetID: "c1"}}},
		{ID: "c", WorkspaceID: "w1", Kind: EventCost, Category: "campaign_spend", AmountMinor: 10000, Effect: EffectIncrease, Currency: "CNY", Recognition: RecognitionRealized, FactStatus: "confirmed", FactConfidence: 1,
			Links: []EvidenceLink{{LinkRole: "allocation", Relationship: "allocated", AllocationBPS: 5000, AttributionConfidence: 1, TargetType: "campaign", TargetID: "c1"}}},
	}
	query := Query{WorkspaceID: "w1", CampaignID: "c1", From: now.Add(-time.Hour), To: now.Add(time.Hour), Limit: -1}
	summary := BuildSummary(events, query, now)
	if summary.Currencies[0].Realized.RevenueMinor != 10000 || summary.Currencies[0].Realized.CostMinor != 5000 || summary.Currencies[0].ROI.ROI == nil || *summary.Currencies[0].ROI.ROI != 1 {
		t.Fatalf("allocated summary=%#v", summary.Currencies[0])
	}

	store := NewMemoryStore(ReferenceInput{})
	bulk := PersistCommand{ID: "cmd", WorkspaceID: "w1", UserID: "u1", CommandType: "import", IdempotencyKey: "bulk", RequestHash: "bulk", CreatedAt: now}
	for index := 0; index < 250; index++ {
		bulk.Events = append(bulk.Events, Event{ID: fmt.Sprintf("e%03d", index), WorkspaceID: "w1", CommandID: "cmd", Kind: EventProxy, Category: "lead_value", AmountMinor: 1, Effect: EffectIncrease, Currency: "CNY", Recognition: RecognitionProxy, OccurredAt: now, FactStatus: "estimated", CreatedAt: now})
	}
	if _, _, err := store.Create(context.Background(), bulk); err != nil {
		t.Fatal(err)
	}
	service := NewService(store)
	service.now = func() time.Time { return now }
	complete, err := service.Summary(context.Background(), Query{WorkspaceID: "w1", From: now.Add(-time.Hour), To: now.Add(time.Hour), Limit: -1})
	if err != nil || complete.EventCount != 250 || complete.Currencies[0].Proxy.ProxyMinor != 250 {
		t.Fatalf("complete summary count=%d payload=%#v err=%v", complete.EventCount, complete.Currencies, err)
	}
}

func TestCreatorEvidenceKeepsPayableAccrued(t *testing.T) {
	now := time.Now().UTC()
	input := ReferenceInput{CreatorOrders: []model.CreatorOrder{{ID: "o1", WorkspaceID: "w1", CreatorID: "creator", Status: model.CreatorOrderPublished, PriceCents: 10000, ServiceFeeCents: 1000, Currency: "CNY"}},
		CreatorSettlements:  []model.CreatorSettlement{{ID: "s1", WorkspaceID: "w1", OrderID: "o1", CreatorID: "creator", Status: model.CreatorSettlementPayable, PriceCents: 10000, ServiceFeeCents: 1000, Currency: "CNY"}},
		CreatorDeliverables: []model.CreatorDeliverable{{ID: "d1", WorkspaceID: "w1", OrderID: "o1", CreatorID: "creator", Status: model.CreatorDeliverablePublished, PublishedAt: &now, ExternalURL: "https://example.test/work"}}}
	items := buildCreatorEvidence(input, "w1", "")
	if len(items) != 1 || items[0].Recognition != RecognitionAccrued || items[0].PaymentConfirmed || items[0].AmountMinor != 11000 || items[0].PublicationProofCount != 1 {
		t.Fatalf("creator evidence=%#v", items)
	}
}
