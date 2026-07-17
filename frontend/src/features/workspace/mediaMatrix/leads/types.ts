export type LeadStage = 'new' | 'qualified' | 'contacted' | 'opportunity' | 'converted' | 'closed_lost' | 'disqualified';

export type Lead = {
  id: string;
  workspaceId: string;
  title: string;
  displayName: string;
  company: string;
  stage: LeadStage;
  ownerUserId: string;
  estimatedValueCents: number;
  currency: string;
  contactability: string;
  nextFollowUpAt?: string;
  convertedAt?: string;
  closedAt?: string;
  version: number;
  createdAt: string;
  updatedAt: string;
};

export type LeadSource = {
  id: string;
  sourceType: string;
  sourceKey: string;
  platformId: string;
  mediaAccountId: string;
  engagementConversationId: string;
  engagementMessageId: string;
  sourceEventId: string;
  contentId: string;
  publishJobId: string;
  campaignId: string;
  occurredAt: string;
  evidence: Record<string, unknown>;
};

export type LeadEvent = {
  id: string;
  actorUserId: string;
  eventType: string;
  beforeState: Record<string, unknown>;
  afterState: Record<string, unknown>;
  occurredAt: string;
};

export type LeadDetail = {
  lead: Lead;
  sources: LeadSource[];
  contacts: Array<{ id: string; kind: string; maskedValue: string; consentStatus: string; contactStatus: string; version: number }>;
  followUps: Array<{ id: string; followUpType: string; status: string; dueAt: string; note: string; outcome: string; version: number }>;
  events: LeadEvent[];
};

export type LeadPage = { items: Lead[]; nextCursor: string; hasMore: boolean };
