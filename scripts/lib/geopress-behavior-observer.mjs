export const BEHAVIOR_PROBES = Object.freeze({
  typed: 'GEOPRESS_TYPE_PROBE_20260711_A7K9',
  pasted: 'GEOPRESS_PASTE_PROBE_20260711_B4M2',
});

const sensitiveKeyPattern = /cookie|token|session|authorization|credential|secret|password|passwd|csrf|xsrf|signature|sign|x-s|x-t/i;

export function summarizePayload(payload, contentType = '', probes = BEHAVIOR_PROBES) {
  const buffer = payload == null
    ? Buffer.alloc(0)
    : Buffer.isBuffer(payload)
      ? payload
      : Buffer.from(String(payload));
  const normalizedContentType = String(contentType).split(';')[0].trim().toLowerCase();
  const result = {
    bytes: buffer.length,
    contentType: normalizedContentType,
    probeMatches: detectProbeMatches(buffer, probes),
  };

  if (buffer.length === 0 || buffer.length > 2 * 1024 * 1024) {
    if (buffer.length > 2 * 1024 * 1024) result.inspectSkipped = 'payload_too_large';
    return result;
  }

  const text = buffer.toString('utf8');
  if (normalizedContentType.includes('json') || looksLikeJSON(text)) {
    try {
      result.format = 'json';
      result.shape = shapeOf(JSON.parse(text));
      return result;
    } catch {
      result.format = 'text';
      return result;
    }
  }

  if (normalizedContentType === 'application/x-www-form-urlencoded') {
    result.format = 'form';
    result.fieldNames = [...new Set([...new URLSearchParams(text).keys()])]
      .filter((key) => !sensitiveKeyPattern.test(key))
      .slice(0, 80);
    return result;
  }

  if (normalizedContentType.startsWith('multipart/form-data')) {
    result.format = 'multipart';
    result.fieldNames = [...text.matchAll(/name="([^"]+)"/g)]
      .map((match) => match[1])
      .filter((key) => !sensitiveKeyPattern.test(key))
      .filter((key, index, values) => values.indexOf(key) === index)
      .slice(0, 80);
    return result;
  }

  result.format = isProbablyText(buffer) ? 'text' : 'binary';
  return result;
}

export function summarizeClipboardEvent(detail, probes = BEHAVIOR_PROBES) {
  const textLength = finiteNonNegative(detail?.textLength);
  const htmlLength = finiteNonNegative(detail?.htmlLength);
  return {
    types: Array.isArray(detail?.types) ? detail.types.map(String).slice(0, 20) : [],
    textLength,
    htmlLength,
    probeMatches: Object.fromEntries(Object.entries(probes).map(([name]) => [name, Boolean(detail?.probeMatches?.[name])])),
  };
}

export function sanitizeObservedUrl(value) {
  try {
    const url = new URL(value);
    if (!['http:', 'https:', 'ws:', 'wss:'].includes(url.protocol)) return `${url.protocol}[redacted]`;
    url.pathname = url.pathname
      .split('/')
      .map((segment) => redactPathSegment(segment))
      .join('/');
    for (const key of [...url.searchParams.keys()]) url.searchParams.set(key, '[redacted]');
    url.hash = '';
    return url.toString();
  } catch {
    return '[invalid-url]';
  }
}

export function shapeOf(value, depth = 0) {
  if (depth >= 5) return valueType(value);
  if (Array.isArray(value)) {
    return value.length > 0 ? [`array(${value.length})`, shapeOf(value[0], depth + 1)] : ['array(0)'];
  }
  if (!value || typeof value !== 'object') return valueType(value);

  const result = {};
  for (const key of Object.keys(value).slice(0, 80)) {
    if (sensitiveKeyPattern.test(key)) {
      result['[sensitive-key]'] = '[redacted]';
      continue;
    }
    result[key] = shapeOf(value[key], depth + 1);
  }
  return result;
}

export function detectProbeMatches(payload, probes = BEHAVIOR_PROBES) {
  const buffer = Buffer.isBuffer(payload) ? payload : Buffer.from(String(payload ?? ''));
  const text = buffer.length <= 2 * 1024 * 1024 ? buffer.toString('utf8') : '';
  return Object.fromEntries(Object.entries(probes).map(([name, probe]) => {
    const candidates = [probe, encodeURIComponent(probe), Buffer.from(probe).toString('base64')];
    return [name, candidates.some((candidate) => text.includes(candidate))];
  }));
}

export function containsAnyProbe(matches) {
  return Object.values(matches || {}).some(Boolean);
}

function redactPathSegment(segment) {
  if (/^\d{8,}$/.test(segment) || /^[a-f0-9]{16,}$/i.test(segment) || /^[A-Za-z0-9_-]{24,}$/.test(segment)) {
    return ':id';
  }
  return segment;
}

function looksLikeJSON(text) {
  const trimmed = text.trim();
  return (trimmed.startsWith('{') && trimmed.endsWith('}')) || (trimmed.startsWith('[') && trimmed.endsWith(']'));
}

function isProbablyText(buffer) {
  if (buffer.length === 0) return true;
  const sample = buffer.subarray(0, Math.min(buffer.length, 2048));
  let printable = 0;
  for (const byte of sample) {
    if (byte === 9 || byte === 10 || byte === 13 || (byte >= 32 && byte <= 126) || byte >= 0xc2) printable += 1;
  }
  return printable / sample.length >= 0.85;
}

function valueType(value) {
  if (value === null) return 'null';
  if (typeof value === 'string') return `string(${value.length})`;
  if (Array.isArray(value)) return `array(${value.length})`;
  return typeof value;
}

function finiteNonNegative(value) {
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : 0;
}
