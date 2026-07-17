import type { EngagementConversation, EngagementDetail, EngagementFilters, EngagementImportPayload, EngagementPage, EngagementReplyCommand } from './types';

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL ?? '/api';

async function engagementRequest<T>(path: string, token: string, workspaceId: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  headers.set('Authorization', `Bearer ${token}`);
  headers.set('X-Workspace-ID', workspaceId);
  if (init?.body) headers.set('Content-Type', 'application/json');
  const response = await fetch(`${API_BASE_URL}${path}`, { ...init, headers });
  if (!response.ok) {
    const text = await response.text();
    try { throw new Error((JSON.parse(text) as { error?: string }).error || text); } catch (error) {
      if (error instanceof SyntaxError) throw new Error(text || `互动请求失败：${response.status}`);
      throw error;
    }
  }
  return response.json() as Promise<T>;
}

export function fetchEngagementConversations(token: string, workspaceId: string, filters: EngagementFilters): Promise<EngagementPage> {
  const params = new URLSearchParams();
  Object.entries(filters).forEach(([key, value]) => {
    if (value !== undefined && value !== '') params.set(key, String(value));
  });
  const suffix = params.size ? `?${params.toString()}` : '';
  return engagementRequest(`/media-account-matrix/engagement/conversations${suffix}`, token, workspaceId);
}

export function fetchEngagementDetail(token: string, workspaceId: string, id: string): Promise<EngagementDetail> {
  return engagementRequest(`/media-account-matrix/engagement/conversations/${encodeURIComponent(id)}`, token, workspaceId);
}

export function patchEngagementConversation(token: string, workspaceId: string, id: string, payload: { expectedVersion: number; status?: string; assignedUserId?: string; tags?: string[] }): Promise<EngagementConversation> {
  return engagementRequest(`/media-account-matrix/engagement/conversations/${encodeURIComponent(id)}`, token, workspaceId, { method: 'PATCH', body: JSON.stringify(payload) });
}

export function markEngagementRead(token: string, workspaceId: string, id: string, lastReadSequence: number): Promise<EngagementConversation> {
  return engagementRequest(`/media-account-matrix/engagement/conversations/${encodeURIComponent(id)}/read`, token, workspaceId, { method: 'POST', body: JSON.stringify({ lastReadSequence }) });
}

export function createEngagementReply(token: string, workspaceId: string, id: string, body: string, replyToMessageId: string): Promise<EngagementReplyCommand> {
  return engagementRequest(`/media-account-matrix/engagement/conversations/${encodeURIComponent(id)}/replies`, token, workspaceId, {
    method: 'POST', headers: { 'Idempotency-Key': `engagement-reply:${id}:${crypto.randomUUID()}` }, body: JSON.stringify({ body, replyToMessageId }),
  });
}

export function confirmManualEngagementReply(token: string, workspaceId: string, commandId: string, externalMessageId: string, evidenceNote: string): Promise<EngagementReplyCommand> {
  return engagementRequest(`/media-account-matrix/engagement/replies/${encodeURIComponent(commandId)}/manual-confirm`, token, workspaceId, {
    method: 'POST', body: JSON.stringify({ externalMessageId, evidenceNote }),
  });
}

export function importEngagementEvidence(token: string, workspaceId: string, payload: EngagementImportPayload): Promise<{ batchId: string; importedCount: number; duplicateCount: number }> {
  return engagementRequest('/media-account-matrix/engagement/imports', token, workspaceId, {
    method: 'POST', headers: { 'Idempotency-Key': `engagement-import:${payload.mediaAccountId}:${crypto.randomUUID()}` }, body: JSON.stringify(payload),
  });
}
