import type { LeadDetail, LeadPage, LeadStage } from './types';

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL ?? '/api';

async function request<T>(path: string, token: string, workspaceId: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  headers.set('Authorization', `Bearer ${token}`);
  headers.set('X-Workspace-ID', workspaceId);
  if (init?.body) headers.set('Content-Type', 'application/json');
  const response = await fetch(`${API_BASE_URL}${path}`, { ...init, headers });
  if (!response.ok) {
    const text = await response.text();
    let message = text;
    try { message = (JSON.parse(text) as { error?: string }).error || text; } catch { /* plain response */ }
    throw new Error(message || `线索请求失败：${response.status}`);
  }
  return response.json() as Promise<T>;
}

export function fetchLeads(token: string, workspaceId: string, filters: { stage?: LeadStage; ownerId?: string } = {}): Promise<LeadPage> {
  const params = new URLSearchParams();
  if (filters.stage) params.set('stage', filters.stage);
  if (filters.ownerId) params.set('ownerId', filters.ownerId);
  const suffix = params.size ? `?${params.toString()}` : '';
  return request(`/media-account-matrix/leads${suffix}`, token, workspaceId);
}

export function fetchLeadDetail(token: string, workspaceId: string, leadId: string): Promise<LeadDetail> {
  return request(`/media-account-matrix/leads/${encodeURIComponent(leadId)}`, token, workspaceId);
}

export function deriveLead(token: string, workspaceId: string, input: { sourceType: string; conversationId?: string; messageId?: string; sourceEventId?: string; sourceKey?: string; title?: string; displayName?: string; company?: string }): Promise<LeadDetail['lead']> {
  return request('/media-account-matrix/leads/derive', token, workspaceId, {
    method: 'POST',
    headers: { 'Idempotency-Key': `matrix-lead:${crypto.randomUUID()}` },
    body: JSON.stringify(input),
  });
}

export function transitionLead(token: string, workspaceId: string, leadId: string, stage: LeadStage, expectedVersion: number, conversionEvidence?: Record<string, unknown>): Promise<LeadDetail['lead']> {
  return request(`/media-account-matrix/leads/${encodeURIComponent(leadId)}/transitions`, token, workspaceId, { method: 'POST', body: JSON.stringify({ stage, expectedVersion, conversionEvidence }) });
}

export function patchLead(token: string, workspaceId: string, leadId: string, payload: { ownerUserId?: string; expectedVersion: number }): Promise<LeadDetail['lead']> {
  return request(`/media-account-matrix/leads/${encodeURIComponent(leadId)}`, token, workspaceId, { method: 'PATCH', body: JSON.stringify(payload) });
}

export function addLeadFollowUp(token: string, workspaceId: string, leadId: string, payload: { ownerUserId?: string; followUpType: string; dueAt: string; note: string }): Promise<unknown> {
  return request(`/media-account-matrix/leads/${encodeURIComponent(leadId)}/follow-ups`, token, workspaceId, { method: 'POST', headers: { 'Idempotency-Key': `lead-followup:${crypto.randomUUID()}` }, body: JSON.stringify(payload) });
}

export function addLeadContact(token: string, workspaceId: string, leadId: string, payload: { kind: string; maskedValue: string; consentStatus: string; contactStatus: string; permittedChannels: string[]; permittedPurposes: string[] }): Promise<unknown> {
  return request(`/media-account-matrix/leads/${encodeURIComponent(leadId)}/contact-points`, token, workspaceId, { method: 'POST', body: JSON.stringify(payload) });
}

export function completeLeadFollowUp(token: string, workspaceId: string, followUpId: string, version: number, outcome: string): Promise<unknown> {
  return request(`/media-account-matrix/leads/follow-ups/${encodeURIComponent(followUpId)}/complete`, token, workspaceId, { method: 'POST', body: JSON.stringify({ version, outcome }) });
}
