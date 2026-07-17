package matrixcommercial

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"

	"geopress/backend/internal/model"
)

type ReferenceInput struct {
	Campaigns           []model.Campaign
	Accounts            []model.MediaAccount
	Contents            []model.Content
	PublishJobs         []model.PublishJob
	PublishResults      []model.PublishResultRecord
	CreatorOrders       []model.CreatorOrder
	CreatorDeliverables []model.CreatorDeliverable
	CreatorSettlements  []model.CreatorSettlement
	CreatorEvidence     []model.CreatorComplianceEvidence
}

type memoryCommand struct {
	hash     string
	eventIDs []string
}

type MemoryStore struct {
	mu       sync.Mutex
	input    ReferenceInput
	events   map[string]Event
	commands map[string]memoryCommand
}

func NewMemoryStore(input ReferenceInput) *MemoryStore {
	return &MemoryStore{input: input, events: map[string]Event{}, commands: map[string]memoryCommand{}}
}

func (s *MemoryStore) SetInput(input ReferenceInput) {
	s.mu.Lock()
	s.input = input
	s.mu.Unlock()
}

func (s *MemoryStore) CommandResult(_ context.Context, workspaceID, userID, key, hash string) ([]Event, bool, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, found := s.commands[workspaceID+"\x00"+userID+"\x00"+key]
	if !found {
		return nil, false, false, nil
	}
	if existing.hash != hash {
		return nil, false, true, nil
	}
	return s.eventsByID(existing.eventIDs), true, false, nil
}

func (s *MemoryStore) Create(_ context.Context, command PersistCommand) ([]Event, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := command.WorkspaceID + "\x00" + command.UserID + "\x00" + command.IdempotencyKey
	if existing, found := s.commands[key]; found {
		if existing.hash != command.RequestHash {
			return nil, false, ErrIdempotencyConflict
		}
		return s.eventsByID(existing.eventIDs), true, nil
	}
	for _, event := range command.Events {
		for _, link := range event.Links {
			if !referenceExists(s.input, command.WorkspaceID, link.TargetType, link.TargetID) {
				return nil, false, ErrReferenceNotFound
			}
		}
		if event.ReversesEventID != "" {
			original, found := s.events[event.ReversesEventID]
			if !found || original.WorkspaceID != command.WorkspaceID {
				return nil, false, ErrEventNotFound
			}
			var corrected int64
			for _, current := range s.events {
				if current.WorkspaceID == command.WorkspaceID && current.ReversesEventID == event.ReversesEventID {
					corrected += current.AmountMinor
				}
			}
			if corrected+event.AmountMinor > original.AmountMinor {
				return nil, false, ErrCorrectionExceeded
			}
		}
	}
	ids := make([]string, 0, len(command.Events))
	for _, event := range command.Events {
		s.events[event.ID] = cloneEvent(event)
		ids = append(ids, event.ID)
	}
	s.commands[key] = memoryCommand{hash: command.RequestHash, eventIDs: ids}
	return s.eventsByID(ids), false, nil
}

func (s *MemoryStore) Get(_ context.Context, workspaceID, eventID string) (Event, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, found := s.events[eventID]
	if !found || item.WorkspaceID != workspaceID {
		return Event{}, false, nil
	}
	return cloneEvent(item), true, nil
}

func (s *MemoryStore) CorrectionTotal(_ context.Context, workspaceID, eventID string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var total int64
	for _, item := range s.events {
		if item.WorkspaceID == workspaceID && item.ReversesEventID == eventID {
			total += item.AmountMinor
		}
	}
	return total, nil
}

func (s *MemoryStore) List(_ context.Context, query Query) ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := []Event{}
	for _, item := range s.events {
		if item.WorkspaceID != query.WorkspaceID || item.OccurredAt.Before(query.From) || item.OccurredAt.After(query.To) ||
			query.Currency != "" && item.Currency != query.Currency || query.Category != "" && item.Category != query.Category ||
			query.Recognition != "" && item.Recognition != query.Recognition || !eventMatchesTargets(item, query) {
			continue
		}
		items = append(items, cloneEvent(item))
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].OccurredAt.Equal(items[j].OccurredAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].OccurredAt.After(items[j].OccurredAt)
	})
	limit := query.Limit
	if limit == -1 {
		return items, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (s *MemoryStore) CreatorEvidence(_ context.Context, workspaceID, orderID string) ([]CreatorEvidence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return buildCreatorEvidence(s.input, workspaceID, orderID), nil
}

func (s *MemoryStore) eventsByID(ids []string) []Event {
	items := make([]Event, 0, len(ids))
	for _, id := range ids {
		if item, found := s.events[id]; found {
			items = append(items, cloneEvent(item))
		}
	}
	return items
}

func referenceExists(input ReferenceInput, workspaceID, targetType, targetID string) bool {
	switch targetType {
	case "campaign":
		return anyMatch(input.Campaigns, workspaceID, targetID, func(item model.Campaign) (string, string) { return item.WorkspaceID, item.ID })
	case "media_account":
		return anyMatch(input.Accounts, workspaceID, targetID, func(item model.MediaAccount) (string, string) { return item.WorkspaceID, item.ID })
	case "content":
		return anyMatch(input.Contents, workspaceID, targetID, func(item model.Content) (string, string) { return item.WorkspaceID, item.ID })
	case "publish_job":
		return anyMatch(input.PublishJobs, workspaceID, targetID, func(item model.PublishJob) (string, string) { return item.WorkspaceID, item.ID })
	case "publish_result":
		return anyMatch(input.PublishResults, workspaceID, targetID, func(item model.PublishResultRecord) (string, string) { return item.WorkspaceID, item.ID })
	case "creator_order":
		return anyMatch(input.CreatorOrders, workspaceID, targetID, func(item model.CreatorOrder) (string, string) { return item.WorkspaceID, item.ID })
	case "creator_deliverable":
		return anyMatch(input.CreatorDeliverables, workspaceID, targetID, func(item model.CreatorDeliverable) (string, string) { return item.WorkspaceID, item.ID })
	case "creator_settlement":
		return anyMatch(input.CreatorSettlements, workspaceID, targetID, func(item model.CreatorSettlement) (string, string) { return item.WorkspaceID, item.ID })
	default:
		return false
	}
}

func anyMatch[T any](items []T, workspaceID, id string, identity func(T) (string, string)) bool {
	for _, item := range items {
		workspace, itemID := identity(item)
		if workspace == workspaceID && itemID == id {
			return true
		}
	}
	return false
}

func eventMatchesTargets(item Event, query Query) bool {
	filters := map[string]string{"campaign": query.CampaignID, "media_account": query.MediaAccountID, "content": query.ContentID, "creator_order": query.CreatorOrderID}
	for targetType, targetID := range filters {
		if targetID == "" {
			continue
		}
		found := false
		for _, link := range item.Links {
			if link.TargetType == targetType && link.TargetID == targetID {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func buildCreatorEvidence(input ReferenceInput, workspaceID, orderID string) []CreatorEvidence {
	items := []CreatorEvidence{}
	for _, order := range input.CreatorOrders {
		if order.WorkspaceID != workspaceID || orderID != "" && order.ID != orderID {
			continue
		}
		item := CreatorEvidence{OrderID: order.ID, CreatorID: order.CreatorID, OrderStatus: string(order.Status), Recognition: RecognitionPlanned,
			AmountMinor: int64(order.PriceCents + order.ServiceFeeCents), Currency: strings.ToUpper(order.Currency), EvidenceStatus: "order_only"}
		for _, settlement := range input.CreatorSettlements {
			if settlement.WorkspaceID != workspaceID || settlement.OrderID != order.ID {
				continue
			}
			item.SettlementID, item.SettlementStatus = settlement.ID, string(settlement.Status)
			item.AmountMinor = int64(settlement.PriceCents + settlement.ServiceFeeCents)
			item.Currency = strings.ToUpper(settlement.Currency)
			switch settlement.Status {
			case model.CreatorSettlementPaid:
				if settlement.PaidAt != nil {
					item.Recognition, item.PaymentConfirmed, item.EvidenceStatus = RecognitionRealized, true, "payment_confirmed"
				} else {
					item.Recognition, item.EvidenceStatus = RecognitionAccrued, "payment_date_missing"
				}
			case model.CreatorSettlementInvoiced, model.CreatorSettlementPayable:
				item.Recognition, item.EvidenceStatus = RecognitionAccrued, "payment_pending"
			default:
				item.EvidenceStatus = "payment_unconfirmed"
			}
		}
		seenProofs := map[string]bool{}
		for _, deliverable := range input.CreatorDeliverables {
			if deliverable.WorkspaceID == workspaceID && deliverable.OrderID == order.ID {
				item.DeliverableCount++
				if deliverable.PublishedAt != nil && (item.LatestPublishedAt == nil || deliverable.PublishedAt.After(*item.LatestPublishedAt)) {
					published := deliverable.PublishedAt.UTC()
					item.LatestPublishedAt = &published
				}
				if deliverable.PublicationProofURL != "" || deliverable.ExternalURL != "" {
					seenProofs[deliverable.ID] = true
				}
			}
		}
		for _, evidence := range input.CreatorEvidence {
			if evidence.WorkspaceID == workspaceID && evidence.OrderID == order.ID && evidence.EvidenceType == model.CreatorEvidencePublicationProof {
				key := evidence.DeliverableID
				if key == "" {
					key = "evidence:" + evidence.ID
				}
				seenProofs[key] = true
			}
		}
		item.PublicationProofCount = len(seenProofs)
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].OrderID < items[j].OrderID })
	return items
}

func cloneEvent(item Event) Event {
	raw, _ := json.Marshal(item)
	var cloned Event
	_ = json.Unmarshal(raw, &cloned)
	return cloned
}
