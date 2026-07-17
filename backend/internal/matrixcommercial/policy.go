package matrixcommercial

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

var categories = map[string]EventKind{
	"advertising_revenue": EventRevenue,
	"commerce_revenue":    EventRevenue,
	"lead_value":          EventProxy,
	"campaign_spend":      EventCost,
	"creator_cost":        EventCost,
	"service_fee":         EventCost,
	"operator_adjustment": "",
}

func ValidateInput(input EventInput) error {
	expected, found := categories[input.Category]
	if !found || input.AmountMinor <= 0 || input.AmountMinor > 9007199254740991 || !validCurrency(input.Currency) || input.OccurredAt.IsZero() {
		return ErrInvalidCommand
	}
	if input.Kind != EventRevenue && input.Kind != EventCost && input.Kind != EventProxy {
		return ErrInvalidCommand
	}
	if expected != "" && input.Kind != expected {
		return ErrInvalidCommand
	}
	if input.Effect != EffectIncrease && input.Effect != EffectDecrease {
		return ErrInvalidCommand
	}
	if input.Recognition != RecognitionPlanned && input.Recognition != RecognitionAccrued && input.Recognition != RecognitionRealized && input.Recognition != RecognitionProxy {
		return ErrInvalidCommand
	}
	if (input.Kind == EventProxy) != (input.Recognition == RecognitionProxy) {
		return ErrInvalidCommand
	}
	if input.FactStatus != "observed" && input.FactStatus != "confirmed" && input.FactStatus != "estimated" || input.FactConfidence < 0 || input.FactConfidence > 1 {
		return ErrInvalidCommand
	}
	allocations := map[string]int{}
	seen := map[string]bool{}
	for _, link := range input.Links {
		if !validLink(link) {
			return ErrInvalidCommand
		}
		key := link.LinkRole + "\x00" + link.TargetType + "\x00" + link.TargetID
		if seen[key] {
			return ErrInvalidCommand
		}
		seen[key] = true
		if link.LinkRole == "allocation" {
			allocations[link.TargetType] += link.AllocationBPS
			if allocations[link.TargetType] > 10000 {
				return ErrInvalidCommand
			}
		}
	}
	return nil
}

func validLink(link LinkInput) bool {
	validTarget := map[string]bool{"campaign": true, "media_account": true, "content": true, "publish_job": true, "publish_result": true,
		"creator_order": true, "creator_deliverable": true, "creator_settlement": true}
	if !validTarget[link.TargetType] || strings.TrimSpace(link.TargetID) == "" || link.AttributionConfidence < 0 || link.AttributionConfidence > 1 {
		return false
	}
	if link.LinkRole == "lineage" {
		return link.AllocationBPS == 0 && (link.Relationship == "direct" || link.Relationship == "operator_asserted" || link.Relationship == "external_id_match")
	}
	return link.LinkRole == "allocation" && link.Relationship == "allocated" && link.AllocationBPS > 0 && link.AllocationBPS <= 10000
}

func validCurrency(value string) bool {
	if len(value) != 3 {
		return false
	}
	for _, char := range value {
		if char < 'A' || char > 'Z' {
			return false
		}
	}
	return true
}

func BuildSummary(events []Event, query Query, evaluatedAt time.Time) Summary {
	byCurrency := map[string][]Event{}
	for _, event := range events {
		if bps := matchingAllocationBPS(event, query); bps >= 0 && bps < 10000 {
			event.AmountMinor = allocatedMinor(event.AmountMinor, bps)
			if event.AmountMinor == 0 {
				continue
			}
		}
		byCurrency[event.Currency] = append(byCurrency[event.Currency], event)
	}
	currencies := make([]string, 0, len(byCurrency))
	for currency := range byCurrency {
		currencies = append(currencies, currency)
	}
	sort.Strings(currencies)
	result := Summary{WorkspaceID: query.WorkspaceID, From: query.From, To: query.To, EvaluatedAt: evaluatedAt, SchemaVersion: SchemaVersion, EventCount: len(events)}
	for _, currency := range currencies {
		result.Currencies = append(result.Currencies, summarizeCurrency(currency, byCurrency[currency], query))
	}
	switch len(result.Currencies) {
	case 0:
		result.OverallROI = ROIResult{Status: "no_realized_facts", Reasons: []string{"no_commercial_events"}, EvidenceIDs: []string{}}
	case 1:
		result.OverallROI = result.Currencies[0].ROI
	default:
		result.OverallROI = ROIResult{Status: "currency_not_comparable", Reasons: []string{"multiple_currencies_require_separate_reporting"}, EvidenceIDs: []string{}}
	}
	return result
}

func summarizeCurrency(currency string, events []Event, query Query) CurrencySummary {
	result := CurrencySummary{Currency: currency}
	eligible := true
	realizedEvidence := []string{}
	for _, event := range events {
		totals := totalsForRecognition(&result, event.Recognition)
		applyAmount(totals, event)
		result.Coverage.EventCount++
		explicit := eventExplicitlyAttributed(event, query)
		if explicit {
			result.Coverage.ExplicitlyAttributedCount++
		}
		if event.FactStatus == "estimated" {
			result.Coverage.EstimatedFactCount++
		} else {
			result.Coverage.ObservedFactCount++
		}
		if event.Recognition == RecognitionRealized && event.Kind != EventProxy {
			if event.FactStatus == "estimated" || event.FactConfidence < 0.8 || !explicit {
				eligible = false
				result.Coverage.ExcludedFromROICount++
			} else {
				realizedEvidence = append(realizedEvidence, event.ID)
			}
		}
	}
	result.ROI = calculateROI(result.Realized, eligible, realizedEvidence)
	return result
}

func totalsForRecognition(summary *CurrencySummary, recognition Recognition) *MoneyTotals {
	switch recognition {
	case RecognitionPlanned:
		return &summary.Planned
	case RecognitionAccrued:
		return &summary.Accrued
	case RecognitionRealized:
		return &summary.Realized
	default:
		return &summary.Proxy
	}
}

func applyAmount(totals *MoneyTotals, event Event) {
	amount := event.AmountMinor
	if event.Effect == EffectDecrease {
		amount = -amount
	}
	switch event.Kind {
	case EventRevenue:
		totals.RevenueMinor += amount
	case EventCost:
		totals.CostMinor += amount
	case EventProxy:
		totals.ProxyMinor += amount
	}
	totals.NetMinor = totals.RevenueMinor - totals.CostMinor
}

func eventExplicitlyAttributed(event Event, query Query) bool {
	targetType, targetID := queryTarget(query)
	for _, link := range event.Links {
		if targetID != "" && (link.TargetType != targetType || link.TargetID != targetID) {
			continue
		}
		if link.AttributionConfidence >= 0.8 && (link.Relationship == "direct" || link.Relationship == "operator_asserted" || link.Relationship == "allocated") {
			return true
		}
	}
	return false
}

func calculateROI(realized MoneyTotals, eligible bool, evidence []string) ROIResult {
	result := ROIResult{EvidenceIDs: uniqueSorted(evidence), Reasons: []string{}}
	if realized.RevenueMinor == 0 && realized.CostMinor == 0 {
		result.Status, result.Reasons = "no_realized_facts", []string{"realized_revenue_and_cost_missing"}
		return result
	}
	if !eligible {
		result.Status, result.Reasons = "insufficient_evidence", []string{"realized_fact_or_attribution_confidence_below_threshold"}
		return result
	}
	if realized.RevenueMinor <= 0 {
		result.Status, result.Reasons = "missing_realized_revenue", []string{"positive_realized_revenue_evidence_required"}
		return result
	}
	if realized.CostMinor <= 0 {
		result.Status, result.Reasons = "missing_positive_cost", []string{"positive_realized_cost_required"}
		return result
	}
	roi := float64(realized.RevenueMinor-realized.CostMinor) / float64(realized.CostMinor)
	roas := float64(realized.RevenueMinor) / float64(realized.CostMinor)
	result.Status, result.ROI, result.ROAS = "comparable", &roi, &roas
	return result
}

func matchingAllocationBPS(event Event, query Query) int {
	targetType, targetID := queryTarget(query)
	if targetID == "" {
		return 10000
	}
	allocation, lineage := 0, false
	for _, link := range event.Links {
		if link.TargetType != targetType || link.TargetID != targetID {
			continue
		}
		if link.LinkRole == "allocation" {
			allocation += link.AllocationBPS
		} else {
			lineage = true
		}
	}
	if allocation > 0 {
		return allocation
	}
	if lineage {
		return 10000
	}
	return -1
}

func queryTarget(query Query) (string, string) {
	for _, item := range []struct{ kind, value string }{{"campaign", query.CampaignID}, {"media_account", query.MediaAccountID}, {"content", query.ContentID}, {"creator_order", query.CreatorOrderID}} {
		if item.value != "" {
			return item.kind, item.value
		}
	}
	return "", ""
}

func allocatedMinor(amount int64, bps int) int64 {
	product := new(big.Int).Mul(big.NewInt(amount), big.NewInt(int64(bps)))
	product.Quo(product, big.NewInt(10000))
	return product.Int64()
}

func commandHash(commandType, sourceType string, inputs []EventInput) string {
	payload, _ := json.Marshal(struct {
		CommandType string
		SourceType  string
		Events      []EventInput
	}{commandType, sourceType, inputs})
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}

func reversalHash(eventID string, amount int64, reason string, confidence float64) string {
	payload, _ := json.Marshal(struct {
		EventID    string
		Amount     int64
		Reason     string
		Confidence float64
	}{eventID, amount, reason, confidence})
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}

func newID(prefix string) string {
	var value [12]byte
	if _, err := rand.Read(value[:]); err == nil {
		return prefix + "_" + hex.EncodeToString(value[:])
	}
	return fmt.Sprintf("%s_%d", prefix, time.Now().UTC().UnixNano())
}

func uniqueSorted(items []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, item := range items {
		if item != "" && !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}
	sort.Strings(result)
	return result
}
