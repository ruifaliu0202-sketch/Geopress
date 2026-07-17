export type CommercialRecognition = 'planned' | 'accrued' | 'realized' | 'proxy';
export type CommercialEventKind = 'revenue' | 'cost' | 'proxy';

export type CommercialEvidenceLink = {
  id: string;
  linkRole: 'lineage' | 'allocation';
  relationship: 'direct' | 'operator_asserted' | 'external_id_match' | 'allocated';
  allocationBps: number;
  attributionConfidence: number;
  targetType: string;
  targetId: string;
};

export type CommercialEvent = {
  id: string;
  kind: CommercialEventKind;
  category: string;
  amountMinor: number;
  effect: 'increase' | 'decrease';
  currency: string;
  recognition: CommercialRecognition;
  occurredAt: string;
  sourceType: string;
  factStatus: 'observed' | 'confirmed' | 'estimated';
  factConfidence: number;
  reversesEventId?: string;
  links: CommercialEvidenceLink[];
};

export type CommercialMoneyTotals = {
  revenueMinor: number;
  costMinor: number;
  proxyMinor: number;
  netMinor: number;
};

export type CommercialROI = {
  status: string;
  roi?: number;
  roas?: number;
  reasons: string[];
  evidenceIds: string[];
};

export type CommercialCurrencySummary = {
  currency: string;
  planned: CommercialMoneyTotals;
  accrued: CommercialMoneyTotals;
  realized: CommercialMoneyTotals;
  proxy: CommercialMoneyTotals;
  roi: CommercialROI;
  attributionCoverage: {
    eventCount: number;
    explicitlyAttributedCount: number;
    observedFactCount: number;
    estimatedFactCount: number;
    excludedFromRoiCount: number;
  };
};

export type CommercialSummary = {
  workspaceId: string;
  from: string;
  to: string;
  evaluatedAt: string;
  schemaVersion: number;
  currencies: CommercialCurrencySummary[];
  overallRoi: CommercialROI;
  eventCount: number;
};

export type CreatorCommercialEvidence = {
  orderId: string;
  creatorId: string;
  orderStatus: string;
  settlementId?: string;
  settlementStatus?: string;
  recognition: CommercialRecognition;
  amountMinor: number;
  currency: string;
  deliverableCount: number;
  publicationProofCount: number;
  latestPublishedAt?: string;
  paymentConfirmed: boolean;
  evidenceStatus: string;
};

export type CommercialQuery = {
  from: string;
  to: string;
  currency?: string;
  accountId?: string;
};

export type CommercialEventInput = {
  kind: CommercialEventKind;
  category: string;
  amountMinor: number;
  currency: string;
  recognition: CommercialRecognition;
  occurredAt: string;
  factStatus: 'observed' | 'confirmed' | 'estimated';
  factConfidence: number;
  links: Array<{
    linkRole: 'lineage';
    relationship: 'operator_asserted';
    attributionConfidence: number;
    targetType: 'media_account';
    targetId: string;
  }>;
};
