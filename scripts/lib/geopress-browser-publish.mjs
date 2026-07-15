import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

import {
  launchPersistentBrowserContext,
  resolveBrowserRuntimePolicy,
} from './geopress-browser-runtime.mjs';
import {
  SemanticActionKind,
  createBrowserInteraction,
} from './geopress-browser-interaction.mjs';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));

export async function runBrowserPublish(config) {
  const args = parseArgs(process.argv.slice(2));
  const profileDir = path.resolve(required(args, 'profile-dir'));
  const title = required(args, 'title').trim();
  const body = required(args, 'body').trim();
  const publishMode = args['publish-mode'] || 'article';
  const publishUrl = args['publish-url'] || config.publishUrl;
  const screenshotDir = path.resolve(args['screenshot-dir'] || path.join(scriptDir, '..', '..', 'runtime'));
  const runtimePolicy = resolveBrowserRuntimePolicy({
    commandLine: args,
    platformUserAgent: config.userAgent,
  });

  if (publishMode !== 'article') {
    throw new Error(`Unsupported publish mode: ${publishMode}`);
  }

const playwright = await importPlaywright();
await mkdir(profileDir, { recursive: true });
await mkdir(screenshotDir, { recursive: true });

emitEvent('load_browser_profile', 'running', `正在加载${config.platformName}浏览器登录态`, {
  profileDir,
  headless: runtimePolicy.descriptor.headless,
  persona: runtimePolicy.persona,
});
const managedBrowser = await launchPersistentBrowserContext({
  playwright,
  profileDir,
  purpose: 'publish',
  runtimePolicy,
});
const { context } = managedBrowser;
emitEvent('load_browser_profile', 'succeeded', `已加载${config.platformName}浏览器登录态`, {
  profileDir,
});

  let page;
  let interaction;
  try {
    page = context.pages()[0] ?? (await context.newPage());
    interaction = createBrowserInteraction(page, { args });
    const runtime = { ...config, profileDir, title, body, publishMode, publishUrl, screenshotDir, interaction };
    const networkCapture = createNetworkCapture(page, runtime);
    const publishOutcome = await publishArticle(page, runtime);
    await page.waitForTimeout(Number(config.postPublishNetworkSettleMs || 3000));
    const networkEvents = await networkCapture.flush();
    const publishIdentity = inferPublishIdentity(networkEvents, publishOutcome, page.url(), runtime);
    const networkCapturePath = await saveNetworkCapture(networkEvents, publishIdentity, runtime);
    const screenshotPath = await saveScreenshot(page, runtime, publishOutcome.status === 'published' ? `${config.platform}-publish-verified` : `${config.platform}-publish-pending`);
    emitResult({
      status: publishOutcome.status,
      message: publishOutcome.message,
      pageUrl: page.url(),
      externalUrl: firstNonEmpty(publishOutcome.externalUrl, publishIdentity.externalUrl),
      externalId: firstNonEmpty(publishOutcome.externalId, publishIdentity.externalId),
      screenshotPath,
      submittedAt: new Date().toISOString(),
      rawStatus: {
        ...(await pageStatus(page)),
        publishOutcome,
        publishIdentity,
        networkCapturePath,
        networkCandidates: publishIdentity.candidates,
        interactionPolicy: interaction.diagnostics(),
        browserRuntime: managedBrowser.descriptor,
      },
    });
  } catch (error) {
    const screenshotPath = page ? await saveScreenshot(page, { screenshotDir }, `${config.platform}-publish-error`).catch(() => '') : '';
    emitEvent('capture_result', 'failed', error.message, {}, {
      screenshotPath,
      interactionPolicy: interaction?.diagnostics(),
    }, 'browser_publish_failed', error.message);
    throw new Error(`${error.message}${screenshotPath ? ` (screenshot: ${screenshotPath})` : ''}`);
  } finally {
    await managedBrowser.close();
  }
}

async function publishArticle(page, config) {
  emitEvent('open_editor', 'running', `正在打开${config.platformName}发布入口`, { publishUrl: config.publishUrl });
  await page.goto(config.publishUrl, { waitUntil: 'domcontentloaded', timeout: 30000 });
  await page.waitForLoadState('networkidle', { timeout: 15000 }).catch(() => undefined);
  emitEvent('open_editor', 'succeeded', `已打开${config.platformName}创作后台`, {}, { pageUrl: page.url() });

  await ensureLoggedIn(page, config);
  await openArticleEditor(page, config);
  await fillArticleEditor(page, config);
  return clickPublish(page, config);
}

async function ensureLoggedIn(page, config) {
  emitEvent('check_login_state', 'running', `正在检查${config.platformName}账号登录态`);
  const status = await pageStatus(page);
  const bodyText = status.bodyText || '';
  if (/login|signin|passport|sso/i.test(status.pageUrl)) {
    emitEvent('check_login_state', 'manual_required', `${config.platformName}登录态已失效，需要重新授权`, {}, { pageUrl: status.pageUrl });
    throw new Error(`${config.platformName} browser profile is not logged in`);
  }
  const loginPattern = config.loginTextPattern || /登录|扫码|二维码|验证码|手机验证码|账号密码/;
  const shellPattern = config.creatorShellPattern || /发布|发文|创作|内容管理|作品管理|数据|账号/;
  if (loginPattern.test(bodyText) && !shellPattern.test(bodyText)) {
    emitEvent('check_login_state', 'manual_required', `${config.platformName}页面要求重新登录`, {}, { pageUrl: status.pageUrl });
    throw new Error(`${config.platformName} browser profile is not logged in`);
  }
  emitEvent('check_login_state', 'succeeded', `${config.platformName}账号登录态可用`, {}, { pageUrl: status.pageUrl });
}

async function openArticleEditor(page, config) {
  emitEvent('open_editor', 'running', `正在进入${config.platformName}文章编辑器`);
  if (await hasEditor(page, config)) {
    emitEvent('open_editor', 'succeeded', `已进入${config.platformName}文章编辑器`, {}, { pageUrl: page.url() });
    return;
  }
  for (const text of config.editorEntryTexts || []) {
    const locator = page.getByText(text, { exact: false }).first();
    if (await locator.isVisible({ timeout: 2000 }).catch(() => false)) {
      await config.interaction.click('publish.open_editor', locator, {
        kind: SemanticActionKind.NAVIGATION,
        allowLocatorFallback: true,
        waitForDOM: true,
      });
      await page.waitForLoadState('networkidle', { timeout: 10000 }).catch(() => undefined);
      await page.waitForTimeout(1500);
      if (await hasEditor(page, config)) {
        emitEvent('open_editor', 'succeeded', `已进入${config.platformName}文章编辑器`, { entryText: text }, { pageUrl: page.url() });
        return;
      }
    }
  }
  emitEvent('open_editor', 'failed', `${config.platformName}文章编辑器未打开`, {}, { pageUrl: page.url() }, 'editor_not_found');
  throw new Error(`${config.platformName} article editor did not open`);
}

async function hasEditor(page, config) {
  return (await firstVisible(page, config.titleSelectors || [])) !== null
    && (await firstVisible(page, config.bodySelectors || [])) !== null;
}

async function fillArticleEditor(page, config) {
  emitEvent('fill_content', 'running', `正在填写${config.platformName}标题和正文`, {
    titleLength: Array.from(config.title || '').length,
    bodyLength: Array.from(config.body || '').length,
  });
  const titleTarget = await firstVisible(page, config.titleSelectors || []);
  if (!titleTarget) {
    emitEvent('fill_content', 'failed', `${config.platformName}标题输入框未找到`, {}, { pageUrl: page.url() }, 'title_input_not_found');
    throw new Error(`${config.platformName} title input was not found`);
  }
  await fillLocator(titleTarget, config.title, config, 'publish.fill_title');

  const bodyTarget = await firstVisible(page, config.bodySelectors || []);
  if (!bodyTarget) {
    emitEvent('fill_content', 'failed', `${config.platformName}正文编辑器未找到`, {}, { pageUrl: page.url() }, 'body_editor_not_found');
    throw new Error(`${config.platformName} body editor was not found`);
  }
  await fillLocator(bodyTarget, config.body, config, 'publish.fill_body');
  await page.waitForTimeout(800);
  emitEvent('fill_content', 'succeeded', `${config.platformName}标题和正文已填写`);
}

async function firstVisible(page, selectors) {
  for (const selector of selectors) {
    const locator = page.locator(selector).first();
    if (await locator.isVisible({ timeout: 1500 }).catch(() => false)) {
      return locator;
    }
  }
  return null;
}

async function fillLocator(locator, value, config, actionName) {
  await config.interaction.focus(`${actionName}.focus`, locator, {
    allowLocatorFallback: true,
    waitForDOMBeforeClick: false,
    waitForDOM: false,
    settleMs: 80,
  });
  await config.interaction.run(actionName, () => locator.fill(value), { settleMs: 120 }).catch(async () => {
    await config.interaction.run(`${actionName}.dom_compatibility_fallback`, () => locator.evaluate((element, nextValue) => {
      if ('value' in element) {
        element.value = nextValue;
        element.dispatchEvent(new Event('input', { bubbles: true }));
        element.dispatchEvent(new Event('change', { bubbles: true }));
        return;
      }
      element.textContent = nextValue;
      element.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText', data: nextValue }));
    }, value), { settleMs: 120 });
  });
}

async function clickPublish(page, config) {
  emitEvent('platform_precheck', 'running', `正在执行${config.platformName}发布前页面校验`);
  const beforeURL = page.url();
  await config.interaction.press('publish.dismiss_overlay', 'Escape', {
    kind: SemanticActionKind.CONFIRMATION,
    waitForDOM: false,
    settleMs: 0,
  }).catch(() => undefined);
  const scrollDelta = await page.evaluate(() => {
    if (document.activeElement instanceof HTMLElement) {
      document.activeElement.blur();
    }
    return Math.max(0, document.body.scrollHeight - window.scrollY - window.innerHeight);
  }).catch(() => 0);
  if (scrollDelta > 0) {
    await config.interaction.scroll('publish.scroll_to_actions', scrollDelta, { settleMs: 0 }).catch(() => undefined);
  }
  await page.waitForTimeout(800);

  const action = await findPublishAction(page, config);
  if (!action) {
    emitEvent('platform_precheck', 'failed', `${config.platformName}发布按钮未找到`, {}, { pageUrl: page.url() }, 'publish_button_not_found');
    throw new Error(`${config.platformName} publish button was not found`);
  }
  emitEvent('platform_precheck', 'succeeded', `${config.platformName}发布前校验通过`, { clickTarget: action.target });
  emitEvent('submit_publish', 'running', `正在提交到${config.platformName}`, { clickTarget: action.target });
  await config.interaction.click('publish.final_submission', action.locator, {
    kind: SemanticActionKind.FINAL_SUBMISSION,
    allowLocatorFallback: true,
    waitForDOM: true,
  });
  await page.waitForLoadState('networkidle', { timeout: 15000 }).catch(() => undefined);
  const outcome = await waitForPublishOutcome(page, config, beforeURL, action.target);
  emitEvent('submit_publish', outcome.status === 'submitted_pending_verification' ? 'manual_required' : 'succeeded', outcome.message, {
    outcomeStatus: outcome.status,
  }, { pageUrl: page.url() });
  return outcome;
}

async function findPublishAction(page, config) {
  for (const text of config.publishTexts || ['发布']) {
    const locators = [
      page.getByRole('button', { name: new RegExp(`^${escapeRegExp(text)}$`) }).last(),
      page.locator('button').filter({ hasText: new RegExp(`^${escapeRegExp(text)}$`) }).last(),
      page.locator('[role="button"]').filter({ hasText: new RegExp(`^${escapeRegExp(text)}$`) }).last(),
      page.getByText(text, { exact: true }).last(),
    ];
    for (const locator of locators) {
      if (await waitVisible(locator, 2500) && await isReasonableAction(locator)) {
        return { locator, target: await locatorTarget(locator, text) };
      }
    }
  }
  return null;
}

async function waitForPublishOutcome(page, config, beforeURL, clickTarget) {
  emitEvent('capture_result', 'running', `正在捕捉${config.platformName}发布结果`);
  const deadline = Date.now() + 30000;
  let lastStatus = await pageStatus(page);
  while (Date.now() < deadline) {
    lastStatus = await pageStatus(page);
    const bodyText = lastStatus.bodyText || '';
    const successText = firstIncluded(bodyText, config.successTexts || []);
    if (successText) {
      emitEvent('capture_result', 'succeeded', `${config.platformName}已返回提交成功提示`, { matchedText: successText }, { pageUrl: lastStatus.pageUrl });
      return {
        status: 'published',
        message: `${config.platformName}已确认提交：${successText}`,
        beforeURL,
        afterURL: lastStatus.pageUrl,
        clickTarget,
        matchedText: successText,
        externalUrl: extractLikelyExternalURL(lastStatus.pageUrl),
      };
    }

    const blockingText = firstIncluded(bodyText, config.blockingTexts || []);
    if (blockingText) {
      emitEvent('capture_result', 'manual_required', `${config.platformName}发布被页面阻断：${blockingText}`, { matchedText: blockingText }, { pageUrl: lastStatus.pageUrl }, 'platform_blocked');
      throw new Error(`${config.platformName} publish was blocked: ${blockingText}`);
    }

    const leftEditor = lastStatus.pageUrl !== beforeURL && !isEditorText(bodyText, config);
    if (leftEditor) {
      emitEvent('capture_result', 'succeeded', `${config.platformName}已离开编辑器，平台已接收提交`, {}, { pageUrl: lastStatus.pageUrl });
      return {
        status: 'published',
        message: `已点击${config.platformName}发布按钮并离开编辑页，平台已接收提交。`,
        beforeURL,
        afterURL: lastStatus.pageUrl,
        clickTarget,
        leftEditor: true,
        externalUrl: extractLikelyExternalURL(lastStatus.pageUrl),
      };
    }

    await page.waitForTimeout(1000);
  }

  emitEvent('capture_result', 'manual_required', `${config.platformName}未返回明确成功提示，需要人工核对`, {}, { pageUrl: lastStatus.pageUrl }, 'pending_verification');
  return {
    status: 'submitted_pending_verification',
    message: `已尝试点击${config.platformName}发布按钮，但未检测到明确成功提示，请人工核对。`,
    beforeURL,
    afterURL: lastStatus.pageUrl,
    clickTarget,
  };
}

function emitEvent(stage, status, message, details = {}, evidence = {}, errorCode = '', errorMessage = '') {
  const title = stageTitle(stage);
  console.log(JSON.stringify({
    type: 'event',
    stage,
    nodeId: stage,
    status,
    title,
    message: message || title,
    details,
    evidence,
    errorCode,
    errorMessage,
  }));
}

function emitResult(result) {
  console.log(JSON.stringify({
    type: 'result',
    result,
  }));
}

function stageTitle(stage) {
  return ({
    load_browser_profile: '加载浏览器登录态',
    check_login_state: '检查账号登录态',
    open_editor: '打开发布编辑器',
    fill_content: '填写发布内容',
    platform_precheck: '平台发布前校验',
    submit_publish: '提交发布',
    capture_result: '捕捉发布结果',
  })[stage] || stage;
}

function isEditorText(bodyText, config) {
  return (config.editorTexts || ['标题', '正文', '发布']).some((value) => bodyText.includes(value));
}

function firstIncluded(value, candidates) {
  return candidates.find((item) => value.includes(item)) || '';
}

function extractLikelyExternalURL(pageUrl) {
  if (/\/(article|a|i|item|news|profile|publish)\//i.test(pageUrl)) {
    return pageUrl;
  }
  return '';
}

async function waitVisible(locator, timeout) {
  try {
    await locator.waitFor({ state: 'visible', timeout });
    return true;
  } catch {
    return false;
  }
}

async function isReasonableAction(locator) {
  const box = await locator.boundingBox().catch(() => null);
  if (!box) {
    return false;
  }
  return box.width > 0 && box.height > 0 && box.width <= 320 && box.height <= 120;
}

async function locatorTarget(locator, label) {
  const box = await locator.boundingBox().catch(() => null);
  if (!box) {
    return { label };
  }
  return {
    label,
    x: Math.round(box.x + box.width / 2),
    y: Math.round(box.y + box.height / 2),
    width: Math.round(box.width),
    height: Math.round(box.height),
  };
}

async function saveScreenshot(page, config, prefix) {
  const file = path.join(config.screenshotDir, `${prefix}-${Date.now()}.png`);
  await page.screenshot({ path: file, fullPage: true });
  return file;
}

async function saveNetworkCapture(events, identity, config) {
  const file = path.join(config.screenshotDir, `${config.platform}-publish-network-${Date.now()}.json`);
  await writeFile(file, JSON.stringify(sanitizeForOutput({ identity, events }), null, 2), 'utf8');
  return file;
}

async function pageStatus(page) {
  return {
    title: await page.title().catch(() => ''),
    pageUrl: page.url(),
    bodyText: await page.locator('body').innerText({ timeout: 3000 }).catch(() => ''),
  };
}

function createNetworkCapture(page, config) {
  const events = [];
  const pending = new Set();
  page.on('response', (response) => {
    const task = captureNetworkResponse(response, events, config).catch(() => undefined);
    pending.add(task);
    task.finally(() => pending.delete(task));
  });
  return {
    async flush() {
      const deadline = Date.now() + 3000;
      while (pending.size > 0 && Date.now() < deadline) {
        await Promise.race([
          Promise.allSettled([...pending]),
          new Promise((resolve) => setTimeout(resolve, 250)),
        ]);
      }
      return [...events];
    },
  };
}

async function captureNetworkResponse(response, events, config) {
  const url = response.url();
  if (!isPlatformResponse(url, config)) {
    return;
  }
  const request = response.request();
  const method = request.method();
  const status = response.status();
  const contentType = response.headers()['content-type'] || '';
  const urlInteresting = isInterestingPublishURL(url, config);
  if (!urlInteresting && !/json/i.test(contentType)) {
    return;
  }

  const bodyText = await response.text().catch(() => '');
  if (!bodyText || bodyText.length > Number(config.maxCaptureBodyBytes || 250000)) {
    return;
  }

  let parsed = null;
  if (/^\s*[\[{]/.test(bodyText)) {
    try {
      parsed = JSON.parse(bodyText);
    } catch {
      parsed = null;
    }
  }
  const idCandidates = parsed ? extractIDCandidates(parsed) : [];
  if (!urlInteresting && idCandidates.length === 0) {
    return;
  }

  const requestPostData = method !== 'GET' && urlInteresting ? request.postData() || '' : '';
  events.push({
    at: new Date().toISOString(),
    url,
    method,
    status,
    resourceType: request.resourceType(),
    contentType: contentType.split(';')[0],
    idCandidates: idCandidates.slice(0, 30),
    requestPostDataSample: requestPostData ? sanitizeText(requestPostData.slice(0, 2000)) : '',
    bodySample: parsed
      ? JSON.stringify(sanitizeForOutput(parsed)).slice(0, 3000)
      : sanitizeText(bodyText.slice(0, 3000)),
  });
  if (events.length > Number(config.maxNetworkEvents || 120)) {
    events.splice(0, events.length - Number(config.maxNetworkEvents || 120));
  }
}

function isPlatformResponse(value, config) {
  try {
    const host = new URL(value).hostname;
    if (config.responseHostPattern && config.responseHostPattern.test(host)) {
      return true;
    }
    const publishHost = new URL(config.publishUrl).hostname;
    return host === publishHost || host.endsWith(`.${publishHost}`);
  } catch {
    return false;
  }
}

function isInterestingPublishURL(value, config) {
  if (config.publishResponseURLPattern && config.publishResponseURLPattern.test(value)) {
    return true;
  }
  return /api|article|content|item|news|publish|post|submit|create|save|draft|opus|doc/i.test(value);
}

function extractIDCandidates(value, pathParts = []) {
  const result = [];
  const seen = new Set();

  const visit = (node, path) => {
    if (result.length >= 120 || node == null) {
      return;
    }
    if (Array.isArray(node)) {
      node.slice(0, 30).forEach((item, index) => visit(item, [...path, String(index)]));
      return;
    }
    if (typeof node === 'object') {
      for (const [key, child] of Object.entries(node)) {
        visit(child, [...path, key]);
      }
      return;
    }

    const key = path[path.length - 1] || '';
    const text = String(node).trim();
    if (!isCandidateIDKey(key, path) || !isCandidateIDValue(text)) {
      return;
    }
    const signature = `${path.join('.')}:${text}`;
    if (seen.has(signature)) {
      return;
    }
    seen.add(signature);
    result.push({
      path: path.join('.'),
      key,
      value: text,
    });
  };

  visit(value, pathParts);
  return result;
}

function isCandidateIDKey(key, pathParts) {
  const normalized = key.replace(/[-_]/g, '').toLowerCase();
  if (/^(articleid|itemid|newsid|docid|docidstr|postid|opusid|contentid|groupid|objectid|publishid|taskid)$/.test(normalized)) {
    return true;
  }
  if (normalized === 'id') {
    return pathParts.some((item) => /article|item|news|doc|publish|post|opus|object|content|task|data|result/i.test(item));
  }
  return false;
}

function isCandidateIDValue(value) {
  if (value.length < 6 || value.length > 96) {
    return false;
  }
  return /^[A-Za-z0-9_-]+$/.test(value);
}

function inferPublishIdentity(events, publishOutcome, pageUrl, config) {
  const deduped = new Map();
  for (const event of events) {
    for (const candidate of event.idCandidates || []) {
      const key = `${candidate.path}:${candidate.value}`;
      if (!deduped.has(key)) {
        deduped.set(key, {
          ...candidate,
          url: event.url,
          method: event.method,
          status: event.status,
          score: scoreIDCandidate(candidate, event.url, config),
        });
      }
    }
  }
  const candidates = [...deduped.values()].sort((left, right) => right.score - left.score).slice(0, 20);
  const best = candidates[0] || null;
  const minScore = Number(config.identityMinScore || 50);
  const strongBest = best && best.score >= minScore && isStrongContentIDCandidate(best);
  const externalId = strongBest ? best.value : '';
  return {
    externalId,
    externalUrl: firstNonEmpty(extractLikelyExternalURL(pageUrl), publishOutcome.externalUrl),
    status: externalId ? 'matched' : 'pending_reconcile',
    inferredFrom: strongBest ? { key: best.key, path: best.path, url: best.url, score: best.score } : null,
    pageUrl,
    publishOutcomeStatus: publishOutcome.status,
    candidates,
  };
}

function scoreIDCandidate(candidate, url, config) {
  const target = `${candidate.key}.${candidate.path}.${url}`.toLowerCase();
  let score = 0;
  if (/article[_-]?id|articleid|news[_-]?id|newsid|doc[_-]?id|docid/.test(target)) score += 110;
  if (/item[_-]?id|itemid|group[_-]?id|groupid/.test(target)) score += 85;
  if (/post[_-]?id|postid|opus[_-]?id|opusid|content[_-]?id|contentid/.test(target)) score += 80;
  if (/publish[_-]?id|publishid/.test(target)) score += 45;
  if (/task[_-]?id|taskid/.test(target)) score += 20;
  if (/\/(api|apiv?|mp|creator|profile|publish|article|content|item|news|submit|create|save)/.test(url.toLowerCase())) score += 25;
  if (/publish|submit|create|save|article|content|item|news|post|doc/.test(url.toLowerCase())) score += 25;
  if (candidate.key.toLowerCase() === 'id') score -= 15;
  if (/user|account|author|avatar|image|file|upload|material|template|category|comment|tag|topic/.test(target)) score -= 55;
  if (config.identityScoreAdjust) {
    score += Number(config.identityScoreAdjust(candidate, url) || 0);
  }
  return score;
}

function isStrongContentIDCandidate(candidate) {
  const target = `${candidate.key}.${candidate.path}.${candidate.url}`.toLowerCase();
  if (/article[_-]?id|articleid|news[_-]?id|newsid|doc[_-]?id|docid|item[_-]?id|itemid|post[_-]?id|postid|opus[_-]?id|opusid|content[_-]?id|contentid|group[_-]?id|groupid/.test(target)) {
    return true;
  }
  return candidate.key.toLowerCase() === 'id'
    && /article|content|item|news|post|doc|publish|submit|create|save/.test(target)
    && !/user|account|author|avatar|image|file|upload|material|template|category|comment|tag|topic/.test(target);
}

function sanitizeForOutput(value, pathParts = []) {
  if (Array.isArray(value)) {
    return value.slice(0, 50).map((item, index) => sanitizeForOutput(item, [...pathParts, String(index)]));
  }
  if (value && typeof value === 'object') {
    const result = {};
    for (const [key, child] of Object.entries(value)) {
      if (isSensitiveKey(key, pathParts)) {
        result[key] = '[redacted]';
        continue;
      }
      result[key] = sanitizeForOutput(child, [...pathParts, key]);
    }
    return result;
  }
  if (typeof value === 'string') {
    return sanitizeText(value);
  }
  return value;
}

function isSensitiveKey(key, pathParts) {
  const target = [...pathParts, key].join('.').toLowerCase();
  return /cookie|token|session|authorization|credential|secret|password|passwd|csrf|xsrf|signature|sign|x-s|x-s-common|x-t/.test(target);
}

function sanitizeText(value) {
  return String(value)
    .replace(/(cookie|token|session|authorization|credential|secret|password|passwd|csrf|xsrf|signature|sign|x-s|x-s-common|x-t)(["'=:\s]+)[^"',\s}]+/gi, '$1$2[redacted]')
    .replace(/Bearer\s+[A-Za-z0-9._-]+/gi, 'Bearer [redacted]');
}

function firstNonEmpty(...values) {
  for (const value of values) {
    if (typeof value === 'string' && value.trim()) {
      return value.trim();
    }
  }
  return '';
}

async function importPlaywright() {
  try {
    const mod = await import('playwright');
    return mod.default ?? mod;
  } catch (firstError) {
    const frontendModule = path.resolve(scriptDir, '..', '..', 'frontend', 'node_modules', 'playwright', 'index.js');
    try {
      const mod = await import(pathToFileURL(frontendModule).href);
      return mod.default ?? mod;
    } catch {
      throw firstError;
    }
  }
}

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function parseArgs(argv) {
  const result = {};
  for (let index = 0; index < argv.length; index += 1) {
    const item = argv[index];
    if (!item.startsWith('--')) {
      continue;
    }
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
  if (!value) {
    throw new Error(`Missing required argument: --${key}`);
  }
  return value;
}
