import type { CreatePublishBatchPayload, PublishBatchTarget } from '../../types';

export function publishBatchPayloadFingerprint(payload: CreatePublishBatchPayload) {
  return JSON.stringify({
    targets: payload.targets.map(normalizePublishBatchTarget),
  });
}

export function createPublishBatchIdempotencyKey() {
  const uuid = globalThis.crypto?.randomUUID?.();
  if (uuid) {
    return `publish-batch-${uuid}`;
  }
  return `publish-batch-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

function normalizePublishBatchTarget(target: PublishBatchTarget): PublishBatchTarget {
  const name = target.name?.trim();
  return {
    variantId: target.variantId.trim(),
    mediaAccountId: target.mediaAccountId.trim(),
    frequency: target.frequency ?? 'once',
    nextRunAt: target.nextRunAt,
    ...(name ? { name } : {}),
  };
}
