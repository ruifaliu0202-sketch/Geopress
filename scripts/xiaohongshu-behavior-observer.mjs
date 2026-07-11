#!/usr/bin/env node

import { appendFile, mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

import {
  BEHAVIOR_PROBES,
  containsAnyProbe,
  detectProbeMatches,
  sanitizeObservedUrl,
  shapeOf,
  summarizeClipboardEvent,
  summarizePayload,
} from './lib/geopress-behavior-observer.mjs';
import { resolveBrowserUserAgent } from './lib/geopress-browser-runtime.mjs';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const projectRoot = path.resolve(scriptDir, '..');
const args = parseArgs(process.argv.slice(2));

if (args.help) {
  printHelp();
  process.exit(0);
}

const profileDir = path.resolve(required(args, 'profile-dir'));
const startUrl = args.url || 'https://creator.xiaohongshu.com/new/home';
const chromePath = args['chrome-path'] || process.env.GEOPRESS_CHROME_PATH || '/usr/bin/google-chrome';
const logDir = path.resolve(args['log-dir'] || path.join(projectRoot, 'runtime', 'debug', 'xhs-behavior-observer'));
const phaseKey = args['phase-key'] || 'F8';
const headless = truthy(args.headless);
const autoCloseMs = nonNegativeNumber(args['auto-close-ms']);
const runId = String(Date.now());
const eventLogFile = path.join(logDir, `events-${runId}.jsonl`);
const summaryFile = path.join(logDir, `summary-${runId}.json`);
const phases = observerPhases();
const startedAt = Date.now();

await mkdir(profileDir, { recursive: true });
await mkdir(logDir, { recursive: true });

let sequence = 0;
let requestSequence = 0;
let phaseIndex = 0;
let closing = false;
let writeQueue = Promise.resolve();
const requestState = new WeakMap();
const phaseStats = Object.fromEntries(phases.map((phase) => [phase.id, emptyPhaseStats()]));

function currentPhase() {
  return phases[Math.min(phaseIndex, phases.length - 1)];
}

function emit(event, options = {}) {
  const envelope = {
    sequence: ++sequence,
    observedAt: new Date().toISOString(),
    relativeMs: Date.now() - startedAt,
    phase: currentPhase().id,
    ...event,
  };
  updateStats(envelope);
  const line = JSON.stringify(envelope);
  writeQueue = writeQueue.then(() => appendFile(eventLogFile, `${line}\n`, 'utf8')).catch(() => undefined);
  if (options.console ?? shouldPrint(envelope)) process.stdout.write(`${line}\n`);
  return envelope;
}

function advancePhase() {
  if (phaseIndex < phases.length - 1) phaseIndex += 1;
  return emit({
    kind: 'phase_started',
    phaseIndex,
    instruction: currentPhase().instruction,
  }, { console: true });
}

const playwright = await importPlaywright();
const chromiumArgs = ['--disable-blink-features=AutomationControlled'];
if (truthy(process.env.GEOPRESS_CHROMIUM_NO_SANDBOX)) {
  chromiumArgs.push('--no-sandbox', '--disable-setuid-sandbox');
}

const context = await playwright.chromium.launchPersistentContext(profileDir, {
  executablePath: chromePath,
  headless,
  viewport: { width: 1440, height: 1000 },
  locale: 'zh-CN',
  userAgent: resolveBrowserUserAgent({ commandLineUserAgent: args['user-agent'] }),
  args: chromiumArgs,
});

await context.exposeBinding('__geopressBehaviorObserve', ({ page, frame }, detail) => {
  if (detail?.kind === 'phase_advance') return advancePhase();
  if (!detail || typeof detail !== 'object') return undefined;

  const event = {
    kind: 'dom_event',
    eventType: safeText(detail.eventType, 60),
    pageUrl: sanitizeObservedUrl(page.url()),
    frameUrl: sanitizeObservedUrl(frame.url()),
    target: sanitizeTarget(detail.target),
    metrics: sanitizeDomMetrics(detail.metrics),
  };
  if (detail.eventType === 'paste') {
    event.clipboard = summarizeClipboardEvent(detail.clipboard);
  }
  emit(event);
  return undefined;
});

await context.addInitScript(installPageObserver, {
  phaseKey,
  probes: BEHAVIOR_PROBES,
});

context.on('request', (request) => observeRequest(request));
context.on('requestfailed', (request) => observeRequestFailure(request));
context.on('response', (response) => void observeResponse(response));
context.on('page', (page) => attachPage(page));
for (const page of context.pages()) attachPage(page);

const page = context.pages()[0] ?? await context.newPage();
await page.goto(startUrl, { waitUntil: 'domcontentloaded', timeout: 45000 });

emit({
  kind: 'observer_ready',
  pageUrl: sanitizeObservedUrl(page.url()),
  title: safeText(await page.title().catch(() => ''), 120),
  phaseKey,
  phaseCount: phases.length,
  probeLengths: Object.fromEntries(Object.entries(BEHAVIOR_PROBES).map(([name, value]) => [name, value.length])),
  eventLogFile,
  summaryFile,
}, { console: true });
emit({
  kind: 'phase_started',
  phaseIndex,
  instruction: currentPhase().instruction,
}, { console: true });

if (autoCloseMs > 0) setTimeout(() => void closeObserver('auto_close'), autoCloseMs);

process.on('SIGINT', () => void closeObserver('sigint'));
process.on('SIGTERM', () => void closeObserver('sigterm'));
context.on('close', () => void closeObserver('browser_closed'));

await new Promise(() => {});

function observeRequest(request) {
  if (!isObservedNetworkUrl(request.url())) return;
  const requestId = ++requestSequence;
  const started = Date.now();
  const contentType = request.headers()['content-type'] || '';
  const payload = summarizePayload(request.postDataBuffer(), contentType);
  const urlMatches = detectProbeMatches(request.url());
  const probeMatches = mergeProbeMatches(payload.probeMatches, urlMatches);
  requestState.set(request, { requestId, started });

  emit({
    kind: 'network_request',
    requestId,
    method: request.method(),
    resourceType: request.resourceType(),
    navigation: request.isNavigationRequest(),
    url: sanitizeObservedUrl(request.url()),
    payload: { ...payload, probeMatches },
  });
}

function observeRequestFailure(request) {
  if (!isObservedNetworkUrl(request.url())) return;
  const state = requestState.get(request) || { requestId: ++requestSequence, started: Date.now() };
  emit({
    kind: 'network_failure',
    requestId: state.requestId,
    method: request.method(),
    resourceType: request.resourceType(),
    url: sanitizeObservedUrl(request.url()),
    durationMs: Date.now() - state.started,
    failure: safeText(request.failure()?.errorText || '', 160),
  }, { console: true });
}

async function observeResponse(response) {
  const request = response.request();
  if (!isObservedNetworkUrl(request.url())) return;
  const state = requestState.get(request) || { requestId: ++requestSequence, started: Date.now() };
  const contentType = response.headers()['content-type'] || '';
  const event = {
    kind: 'network_response',
    requestId: state.requestId,
    method: request.method(),
    resourceType: request.resourceType(),
    status: response.status(),
    contentType: contentType.split(';')[0],
    url: sanitizeObservedUrl(response.url()),
    durationMs: Date.now() - state.started,
  };

  const contentLength = Number(response.headers()['content-length'] || 0);
  if (/json/i.test(contentType) && isXiaohongshuUrl(response.url()) && contentLength <= 1024 * 1024) {
    const body = await response.json().catch(() => undefined);
    if (body !== undefined) event.responseShape = shapeOf(body);
  }
  emit(event, { console: response.status() >= 400 });
}

function attachPage(observedPage) {
  observedPage.on('framenavigated', (frame) => {
    if (frame !== observedPage.mainFrame()) return;
    emit({ kind: 'navigation', url: sanitizeObservedUrl(frame.url()) }, { console: true });
  });
  observedPage.on('popup', (popup) => {
    emit({
      kind: 'popup',
      openerUrl: sanitizeObservedUrl(observedPage.url()),
      url: sanitizeObservedUrl(popup.url()),
    }, { console: true });
  });
  observedPage.on('websocket', (socket) => {
    const url = sanitizeObservedUrl(socket.url());
    emit({ kind: 'websocket_open', url });
    socket.on('framesent', ({ payload }) => {
      emit({ kind: 'websocket_frame_sent', url, payload: summarizePayload(payload, 'application/websocket') });
    });
    socket.on('framereceived', ({ payload }) => {
      emit({ kind: 'websocket_frame_received', url, bytes: Buffer.byteLength(payload) });
    });
    socket.on('socketerror', (error) => {
      emit({ kind: 'websocket_error', url, error: safeText(error, 160) }, { console: true });
    });
    socket.on('close', () => emit({ kind: 'websocket_close', url }));
  });
}

async function closeObserver(reason) {
  if (closing) return;
  closing = true;
  emit({ kind: 'observer_stopping', reason, eventLogFile, summaryFile }, { console: true });
  await context.close().catch(() => undefined);
  await writeQueue;
  await writeFile(summaryFile, JSON.stringify({
    runId,
    startedAt: new Date(startedAt).toISOString(),
    stoppedAt: new Date().toISOString(),
    reason,
    phases,
    phaseStats,
    eventLogFile,
  }, null, 2), 'utf8');
  process.exit(0);
}

function updateStats(event) {
  const stats = phaseStats[event.phase] || (phaseStats[event.phase] = emptyPhaseStats());
  if (event.kind === 'dom_event') {
    increment(stats.domEvents, event.eventType || 'unknown');
  } else if (event.kind === 'network_request') {
    stats.network.requests += 1;
    stats.network.requestBytes += event.payload?.bytes || 0;
    increment(stats.network.hosts, hostnameOf(event.url));
    increment(stats.network.resourceTypes, event.resourceType || 'unknown');
    for (const [name, matched] of Object.entries(event.payload?.probeMatches || {})) {
      if (matched) stats.network.probeMatches[name] += 1;
    }
  } else if (event.kind === 'network_response') {
    stats.network.responses += 1;
    if (event.status >= 400) stats.network.errorResponses += 1;
  } else if (event.kind === 'network_failure') {
    stats.network.failures += 1;
  } else if (event.kind === 'websocket_frame_sent') {
    stats.network.websocketFramesSent += 1;
    stats.network.websocketBytesSent += event.payload?.bytes || 0;
    for (const [name, matched] of Object.entries(event.payload?.probeMatches || {})) {
      if (matched) stats.network.probeMatches[name] += 1;
    }
  }
}

function emptyPhaseStats() {
  return {
    domEvents: {},
    network: {
      requests: 0,
      responses: 0,
      failures: 0,
      errorResponses: 0,
      requestBytes: 0,
      websocketFramesSent: 0,
      websocketBytesSent: 0,
      hosts: {},
      resourceTypes: {},
      probeMatches: Object.fromEntries(Object.keys(BEHAVIOR_PROBES).map((name) => [name, 0])),
    },
  };
}

function shouldPrint(event) {
  if (['observer_ready', 'phase_started', 'observer_stopping', 'navigation', 'popup', 'network_failure', 'websocket_error'].includes(event.kind)) {
    return true;
  }
  if (event.kind === 'dom_event') {
    return ['click', 'paste', 'copy', 'cut', 'visibilitychange'].includes(event.eventType);
  }
  if (event.kind === 'network_request') return containsAnyProbe(event.payload?.probeMatches);
  if (event.kind === 'network_response') return event.status >= 400;
  if (event.kind === 'websocket_frame_sent') return containsAnyProbe(event.payload?.probeMatches);
  return false;
}

function sanitizeTarget(target) {
  if (!target || typeof target !== 'object') return {};
  return {
    tag: safeText(target.tag, 30),
    role: safeText(target.role, 50),
    type: safeText(target.type, 40),
    id: safeText(target.id, 80),
    className: safeText(target.className, 160),
    label: target.editable ? '[editable-content-redacted]' : safeText(target.label, 120),
    editable: Boolean(target.editable),
  };
}

function sanitizeDomMetrics(metrics) {
  if (!metrics || typeof metrics !== 'object') return {};
  const allowed = [
    'button', 'pointerType', 'keyClass', 'inputType', 'isComposing', 'contentLength', 'lengthDelta',
    'selectedLength', 'moveCount', 'distance', 'durationMs', 'wheelCount', 'wheelDistance', 'visible',
  ];
  return Object.fromEntries(allowed
    .filter((key) => metrics[key] !== undefined)
    .map((key) => [key, typeof metrics[key] === 'string' ? safeText(metrics[key], 80) : metrics[key]]));
}

function observerPhases() {
  return [
    { id: 'baseline_idle', instruction: 'Wait 15 seconds without mouse or keyboard input, then press F8.' },
    { id: 'mouse_only', instruction: 'Move the mouse for 15 seconds without clicking or scrolling, then press F8.' },
    { id: 'navigation', instruction: 'Open note manager, switch one tab, return home, wait 5 seconds, then press F8.' },
    { id: 'open_editor', instruction: 'Open long-form creation and start a new draft, wait 5 seconds, then press F8.' },
    { id: 'manual_typing', instruction: 'Manually type the TYPE probe into the title, wait 10 seconds, then press F8.' },
    { id: 'paste', instruction: 'Paste the PASTE probe into the body, wait 10 seconds, then press F8.' },
    { id: 'copy', instruction: 'Select the pasted probe and copy it, click outside, wait 5 seconds, then press F8.' },
    { id: 'cut_undo', instruction: 'Select the pasted probe, cut it, undo once, wait 10 seconds, then press F8.' },
    { id: 'formatting', instruction: 'Select body text and use one formatting control, undo, redo, wait 10 seconds, then press F8.' },
    { id: 'autosave_idle', instruction: 'Do nothing for 20 seconds to observe autosave or delayed telemetry, then press F8.' },
    { id: 'optional_draft_save', instruction: 'Optionally save as draft only; do not publish. Wait 15 seconds, then press F8.' },
    { id: 'complete', instruction: 'Close the browser and send the completion confirmation.' },
  ];
}

function installPageObserver(config) {
  if (globalThis.__geopressBehaviorObserverInstalled) return;
  globalThis.__geopressBehaviorObserverInstalled = true;

  const binding = globalThis.__geopressBehaviorObserve;
  const previousLengths = new WeakMap();
  let lastKeyAt = 0;
  let mouse = { count: 0, distance: 0, startedAt: 0, lastX: null, lastY: null };
  let wheel = { count: 0, distance: 0, startedAt: 0 };

  function send(eventType, target, metrics = {}, extra = {}) {
    if (typeof binding !== 'function') return;
    binding({ eventType, target: describeTarget(target), metrics, ...extra }).catch(() => undefined);
  }

  function describeTarget(target) {
    const element = target instanceof Element ? target : null;
    if (!element) return {};
    const actionable = element.closest('button,a,[role="button"],[role="link"],input,textarea,label,li,[contenteditable="true"],.ProseMirror,[class*="menu-item"],[class*="tab-item"],[class*="button"]');
    const action = actionable || element;
    const editable = Boolean(action.matches('input,textarea,[contenteditable="true"],.ProseMirror') || action.closest('[contenteditable="true"],.ProseMirror'));
    const className = typeof action.className === 'string' ? action.className : '';
    const label = editable || !actionable
      ? ''
      : (action.getAttribute('aria-label') || action.getAttribute('title') || action.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 120);
    return {
      tag: action.tagName.toLowerCase(),
      role: action.getAttribute('role') || '',
      type: action.getAttribute('type') || '',
      id: action.id || '',
      className: className.slice(0, 160),
      label,
      editable,
    };
  }

  function contentLength(target) {
    if (target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement) return target.value.length;
    if (target instanceof Element && (target.isContentEditable || target.closest('[contenteditable="true"],.ProseMirror'))) {
      const editor = target.closest('[contenteditable="true"],.ProseMirror') || target;
      return (editor.textContent || '').length;
    }
    return 0;
  }

  function keyClass(event) {
    const key = String(event.key || '').toLowerCase();
    if ((event.ctrlKey || event.metaKey) && key === 'v') return 'paste_shortcut';
    if ((event.ctrlKey || event.metaKey) && key === 'c') return 'copy_shortcut';
    if ((event.ctrlKey || event.metaKey) && key === 'x') return 'cut_shortcut';
    if ((event.ctrlKey || event.metaKey) && key === 'z' && event.shiftKey) return 'redo_shortcut';
    if ((event.ctrlKey || event.metaKey) && key === 'z') return 'undo_shortcut';
    if ((event.ctrlKey || event.metaKey) && key === 'y') return 'redo_shortcut';
    if (key.length === 1) return 'printable';
    if (['backspace', 'delete', 'enter', 'tab'].includes(key)) return key;
    if (key.startsWith('arrow') || ['home', 'end', 'pageup', 'pagedown'].includes(key)) return 'navigation';
    if (['shift', 'control', 'alt', 'meta'].includes(key)) return 'modifier';
    return 'other';
  }

  function probeMatches(text) {
    return Object.fromEntries(Object.entries(config.probes).map(([name, probe]) => [name, String(text).includes(probe)]));
  }

  function selectedLength(target) {
    if (target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement) {
      return Math.max(0, (target.selectionEnd ?? 0) - (target.selectionStart ?? 0));
    }
    return String(getSelection()?.toString() || '').length;
  }

  addEventListener('keydown', (event) => {
    if (window === window.top && event.key === config.phaseKey) {
      event.preventDefault();
      event.stopImmediatePropagation();
      binding({ kind: 'phase_advance' }).catch(() => undefined);
      return;
    }
    const now = performance.now();
    send('keydown', event.target, {
      keyClass: keyClass(event),
      durationMs: lastKeyAt ? Math.round(now - lastKeyAt) : 0,
    });
    lastKeyAt = now;
  }, true);

  addEventListener('keyup', (event) => {
    if (window === window.top && event.key === config.phaseKey) {
      event.preventDefault();
      event.stopImmediatePropagation();
    }
  }, true);

  addEventListener('pointerdown', (event) => {
    send('pointerdown', event.target, { button: event.button, pointerType: event.pointerType || '' });
  }, true);
  addEventListener('click', (event) => {
    send('click', event.target, { button: event.button, pointerType: event.pointerType || '' });
  }, true);
  addEventListener('focusin', (event) => send('focusin', event.target), true);
  addEventListener('focusout', (event) => send('focusout', event.target), true);
  addEventListener('beforeinput', (event) => {
    const length = contentLength(event.target);
    previousLengths.set(event.target, length);
    send('beforeinput', event.target, {
      inputType: event.inputType || '',
      isComposing: Boolean(event.isComposing),
      contentLength: length,
    });
  }, true);
  addEventListener('input', (event) => {
    const length = contentLength(event.target);
    const previous = previousLengths.get(event.target) ?? length;
    send('input', event.target, {
      inputType: event.inputType || '',
      isComposing: Boolean(event.isComposing),
      contentLength: length,
      lengthDelta: length - previous,
    });
    previousLengths.set(event.target, length);
  }, true);
  addEventListener('paste', (event) => {
    const text = event.clipboardData?.getData('text/plain') || '';
    const html = event.clipboardData?.getData('text/html') || '';
    send('paste', event.target, {}, {
      clipboard: {
        types: [...(event.clipboardData?.types || [])],
        textLength: text.length,
        htmlLength: html.length,
        probeMatches: probeMatches(text),
      },
    });
  }, true);
  addEventListener('copy', (event) => {
    send('copy', event.target, { selectedLength: selectedLength(event.target) });
  }, true);
  addEventListener('cut', (event) => {
    send('cut', event.target, { selectedLength: selectedLength(event.target) });
  }, true);
  addEventListener('compositionstart', (event) => send('compositionstart', event.target), true);
  addEventListener('compositionend', (event) => send('compositionend', event.target), true);
  addEventListener('visibilitychange', () => send('visibilitychange', document.documentElement, { visible: !document.hidden }), true);

  addEventListener('mousemove', (event) => {
    const now = performance.now();
    if (!mouse.startedAt) mouse.startedAt = now;
    if (mouse.lastX !== null && mouse.lastY !== null) mouse.distance += Math.hypot(event.clientX - mouse.lastX, event.clientY - mouse.lastY);
    mouse.lastX = event.clientX;
    mouse.lastY = event.clientY;
    mouse.count += 1;
  }, { capture: true, passive: true });

  addEventListener('wheel', (event) => {
    if (!wheel.startedAt) wheel.startedAt = performance.now();
    wheel.count += 1;
    wheel.distance += Math.abs(event.deltaY) + Math.abs(event.deltaX);
  }, { capture: true, passive: true });

  setInterval(() => {
    const now = performance.now();
    if (mouse.count > 0) {
      send('mousemove_batch', document.documentElement, {
        moveCount: mouse.count,
        distance: Math.round(mouse.distance),
        durationMs: Math.round(now - mouse.startedAt),
      });
      mouse = { count: 0, distance: 0, startedAt: 0, lastX: null, lastY: null };
    }
    if (wheel.count > 0) {
      send('wheel_batch', document.documentElement, {
        wheelCount: wheel.count,
        wheelDistance: Math.round(wheel.distance),
        durationMs: Math.round(now - wheel.startedAt),
      });
      wheel = { count: 0, distance: 0, startedAt: 0 };
    }
  }, 1000);
}

async function importPlaywright() {
  try {
    const mod = await import('playwright');
    return mod.default ?? mod;
  } catch (firstError) {
    const frontendModule = path.resolve(projectRoot, 'frontend', 'node_modules', 'playwright', 'index.js');
    try {
      const mod = await import(pathToFileURL(frontendModule).href);
      return mod.default ?? mod;
    } catch {
      throw firstError;
    }
  }
}

function isObservedNetworkUrl(value) {
  try {
    return ['http:', 'https:', 'ws:', 'wss:'].includes(new URL(value).protocol);
  } catch {
    return false;
  }
}

function isXiaohongshuUrl(value) {
  try {
    const hostname = new URL(value).hostname.toLowerCase();
    return hostname === 'xiaohongshu.com' || hostname.endsWith('.xiaohongshu.com') || hostname.endsWith('.xhscdn.com');
  } catch {
    return false;
  }
}

function mergeProbeMatches(left, right) {
  return Object.fromEntries(Object.keys(BEHAVIOR_PROBES).map((name) => [name, Boolean(left?.[name] || right?.[name])]));
}

function increment(target, key) {
  target[key] = (target[key] || 0) + 1;
}

function hostnameOf(value) {
  try {
    return new URL(value).hostname || '[unknown]';
  } catch {
    return '[unknown]';
  }
}

function safeText(value, limit) {
  return String(value || '')
    .replace(/1\d{10}/g, '[phone]')
    .replace(/[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}/gi, '[email]')
    .replace(/\b\d{8,}\b/g, '[id]')
    .slice(0, limit);
}

function parseArgs(argv) {
  const result = {};
  for (let index = 0; index < argv.length; index += 1) {
    const item = argv[index];
    if (!item.startsWith('--')) continue;
    const key = item.slice(2);
    const next = argv[index + 1];
    if (!next || next.startsWith('--')) {
      result[key] = 'true';
      continue;
    }
    result[key] = next;
    index += 1;
  }
  return result;
}

function required(values, key) {
  const value = values[key];
  if (!value) throw new Error(`Missing required argument --${key}`);
  return value;
}

function truthy(value) {
  return ['1', 'true', 'yes'].includes(String(value || '').toLowerCase());
}

function nonNegativeNumber(value) {
  const parsed = Number(value || 0);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : 0;
}

function printHelp() {
  process.stdout.write(`Usage: node scripts/xiaohongshu-behavior-observer.mjs --profile-dir <path> [options]\n\n`);
  process.stdout.write(`Options:\n`);
  process.stdout.write(`  --url <url>             Start URL (default: Xiaohongshu creator home)\n`);
  process.stdout.write(`  --chrome-path <path>    Chrome/Chromium executable\n`);
  process.stdout.write(`  --log-dir <path>        Sanitized JSONL and summary output directory\n`);
  process.stdout.write(`  --phase-key <key>       Local phase marker key (default: F8)\n`);
  process.stdout.write(`  --headless              Run headless for isolated validation only\n`);
  process.stdout.write(`  --auto-close-ms <ms>    Close automatically for isolated validation\n`);
}
