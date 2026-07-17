import type { CommercialEvent, CommercialEventInput, CommercialQuery, CommercialSummary, CreatorCommercialEvidence } from './types';

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL ?? '/api';

async function commercialRequest<T>(path: string, token: string, workspaceId: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  headers.set('Authorization', `Bearer ${token}`);
  headers.set('X-Workspace-ID', workspaceId);
  if (init?.body) headers.set('Content-Type', 'application/json');
  const response = await fetch(`${API_BASE_URL}${path}`, { ...init, headers });
  if (!response.ok) {
    const text = await response.text();
    try {
      const payload = JSON.parse(text) as { error?: string };
      throw new Error(payload.error || `商业数据请求失败 (${response.status})`);
    } catch (error) {
      if (error instanceof SyntaxError) throw new Error(text || `商业数据请求失败 (${response.status})`);
      throw error;
    }
  }
  return response.json() as Promise<T>;
}

function queryString(query: CommercialQuery) {
  const params = new URLSearchParams();
  Object.entries(query).forEach(([key, value]) => { if (value) params.set(key, value); });
  return params.toString();
}

export function fetchCommercialSummary(token: string, workspaceId: string, query: CommercialQuery) {
  return commercialRequest<CommercialSummary>(`/media-account-matrix/commercial/summary?${queryString(query)}`, token, workspaceId);
}

export async function fetchCommercialEvents(token: string, workspaceId: string, query: CommercialQuery) {
  const response = await commercialRequest<{ items: CommercialEvent[] }>(`/media-account-matrix/commercial/events?${queryString(query)}`, token, workspaceId);
  return response.items;
}

export async function fetchCreatorCommercialEvidence(token: string, workspaceId: string) {
  const response = await commercialRequest<{ items: CreatorCommercialEvidence[] }>('/media-account-matrix/commercial/creator-evidence', token, workspaceId);
  return response.items;
}

export async function fetchCommercialWorkspaceRole(token: string, workspaceId: string, userId: string) {
  const response = await commercialRequest<{ items: Array<{ userId: string; role: string }> }>('/media-account-matrix/workspace-members', token, workspaceId);
  return response.items.find((item) => item.userId === userId)?.role ?? '';
}

export async function createCommercialEvent(token: string, workspaceId: string, input: CommercialEventInput, idempotencyKey: string) {
  const response = await commercialRequest<{ items: CommercialEvent[] }>('/media-account-matrix/commercial/events', token, workspaceId, {
    method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input),
  });
  return response.items[0];
}

export async function reverseCommercialEvent(token: string, workspaceId: string, eventId: string, idempotencyKey: string) {
  const response = await commercialRequest<{ items: CommercialEvent[] }>(`/media-account-matrix/commercial/events/${encodeURIComponent(eventId)}/reversals`, token, workspaceId, {
    method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify({ amountMinor: 0, reason: 'operator_full_reversal', factConfidence: 0.9 }),
  });
  return response.items[0];
}
