#!/usr/bin/env node

import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

import {
  SemanticActionKind,
  createBrowserInteraction,
} from './lib/geopress-browser-interaction.mjs';
import {
  launchPersistentBrowserContext,
  resolveBrowserRuntimePolicy,
} from './lib/geopress-browser-runtime.mjs';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const args = parseArgs(process.argv.slice(2));
const profileDir = path.resolve(required(args, 'profile-dir'));
const title = required(args, 'title').trim();
const body = required(args, 'body').trim();
const publishMode = args['publish-mode'] || 'long_article';
const platformPayload = parsePlatformPayload(required(args, 'platform-payload-json'));
const runtimePolicy = resolveBrowserRuntimePolicy({ commandLine: args });
const publishUrl = args['publish-url'] || 'https://creator.xiaohongshu.com/publish/publish?from=homepage&target=article';
const screenshotDir = path.resolve(args['screenshot-dir'] || path.join(scriptDir, '..', 'runtime'));

if (publishMode !== 'long_article') {
  throw new Error(`Unsupported publish mode: ${publishMode}`);
}

class ManualRequiredError extends Error {
  constructor(message, stage, errorCode, details = {}) {
    super(message);
    this.name = 'ManualRequiredError';
    this.stage = stage;
    this.errorCode = errorCode;
    this.details = details;
  }
}

const templateCandidatesByIntent = Object.freeze({
  minimal: ['黑白极简', '简约基础', '素雅底纹', '清晰明朗'],
  literary: ['文艺清新', '黄昏手稿', '平实叙事', '札记集尘'],
  structured: ['逻辑结构', '理性现代', '交叉拓扑', '优雅几何', '清晰明朗'],
  notebook: ['灵感备忘', '手帐书写', '札记集尘', '涂鸦马克'],
  visual: ['大图纯享', '杂志先锋', '拼接色块', '线条复古', '轻感明快'],
});

const declarationTextByType = Object.freeze({
  fictional_entertainment: '虚构演绎，仅供娱乐',
  ai_generated: '笔记含AI合成内容',
  marketing: '内容包含营销广告',
  content_source: '内容来源声明',
});

const contentSourceText = Object.freeze({
  self_created: '自主拍摄',
  reposted: '来源转载',
});

const visibilityTextByValue = Object.freeze({
  public: '公开可见',
  private: '仅自己可见',
  mutual: '仅互关好友可见',
});

const playwright = await importPlaywright();
await mkdir(profileDir, { recursive: true });
await mkdir(screenshotDir, { recursive: true });

emitEvent('load_browser_profile', 'running', '正在加载小红书浏览器登录态', {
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
emitEvent('load_browser_profile', 'succeeded', '已加载小红书浏览器登录态', {
  profileDir,
});

let page;
let actionPolicy;
try {
  page = context.pages()[0] ?? (await context.newPage());
  actionPolicy = createBrowserInteraction(page, { args });
  const networkCapture = createNetworkCapture(page);
  const publishOutcome = await publishLongArticle(page);
  await page.waitForTimeout(3000);
  const networkEvents = await networkCapture.flush();
  const publishIdentity = inferPublishIdentity(networkEvents, publishOutcome, page.url());
  const networkCapturePath = await saveNetworkCapture(networkEvents, publishIdentity);
  const screenshotPath = await saveScreenshot(page, publishOutcome.status === 'published' ? 'xhs-publish-verified' : 'xhs-publish-pending-verification');
  emitResult({
    status: publishOutcome.status,
    message: publishOutcome.message,
    externalId: publishIdentity.externalId,
    externalUrl: publishIdentity.externalUrl,
    pageUrl: page.url(),
    screenshotPath,
    submittedAt: new Date().toISOString(),
    rawStatus: {
      ...(await pageStatus(page)),
      publishOutcome,
      publishIdentity,
      networkCapturePath,
      networkCandidates: publishIdentity.candidates,
      interactionPolicy: actionPolicy.diagnostics(),
      browserRuntime: managedBrowser.descriptor,
    },
  });
} catch (error) {
  const screenshotPath = page ? await saveScreenshot(page, 'xhs-publish-error').catch(() => '') : '';
  if (error instanceof ManualRequiredError) {
    emitResult({
      status: 'manual_required',
      message: error.message,
      externalId: '',
      externalUrl: '',
      pageUrl: page?.url() || '',
      screenshotPath,
      submittedAt: '',
      rawStatus: {
        ...(page ? await pageStatus(page) : {}),
        stoppedBeforeSubmit: true,
        stage: error.stage,
        errorCode: error.errorCode,
        details: error.details,
        interactionPolicy: actionPolicy?.diagnostics(),
      },
    });
  } else {
    emitEvent('capture_result', 'failed', error.message, {}, { screenshotPath }, 'xiaohongshu_publish_failed', error.message);
    throw new Error(`${error.message}${screenshotPath ? ` (screenshot: ${screenshotPath})` : ''}`);
  }
} finally {
  await managedBrowser.close();
}

async function publishLongArticle(page) {
  emitEvent('open_editor', 'running', '正在打开小红书长文发布入口', { publishUrl });
  await page.goto(publishUrl, { waitUntil: 'domcontentloaded', timeout: 30000 });
  await page.waitForLoadState('networkidle', { timeout: 15000 }).catch(() => undefined);
  await actionPolicy.settle({ settleMs: 0, waitForDOM: true });
  emitEvent('open_editor', 'succeeded', '已打开小红书创作后台', {}, { pageUrl: page.url() });

  await ensureLoggedIn(page);
  await openLongArticleEditor(page);
  await fillLongArticleEditor(page);
  emitEvent('platform_precheck', 'running', '正在执行小红书一键排版和发布设置校验');
  await clickExactText(page, '一键排版');
  await waitForAnyText(page, ['选择模板', '下一步'], 30000);
  await applyTemplateIntent(page);
  await applyCoverSettings(page);
  await clickExactText(page, '下一步');
  await waitForFinalSettings(page);
  await fillFinalSettings(page);
  await applyContentDeclaration(page);
  await applyVisibility(page);
  await applyPermissions(page);
  emitEvent('platform_precheck', 'succeeded', '小红书发布设置已完成');
  return clickPublish(page);
}

async function ensureLoggedIn(page) {
  emitEvent('check_login_state', 'running', '正在检查小红书账号登录态');
  const currentURL = page.url();
  if (/login/i.test(currentURL)) {
    emitEvent('check_login_state', 'failed', '小红书登录态已失效，需要重新授权', {}, { pageUrl: currentURL }, 'login_expired');
    throw new Error('Xiaohongshu browser profile is not logged in');
  }
  const hasLoginText = await page.getByText('登录', { exact: true }).count().catch(() => 0);
  const hasCreatorShell = await page.getByText('创作服务平台', { exact: true }).count().catch(() => 0);
  if (hasLoginText > 0 && hasCreatorShell === 0) {
    emitEvent('check_login_state', 'failed', '小红书页面要求重新登录', {}, { pageUrl: page.url() }, 'login_required');
    throw new Error('Xiaohongshu browser profile is not logged in');
  }
  emitEvent('check_login_state', 'succeeded', '小红书账号登录态可用', {}, { pageUrl: page.url() });
}

async function openLongArticleEditor(page) {
  emitEvent('open_editor', 'running', '正在进入小红书长文编辑器');
  if (await visibleCount(page.locator('textarea[placeholder="输入标题"]')) > 0) {
    emitEvent('open_editor', 'succeeded', '已进入小红书长文编辑器', {}, { pageUrl: page.url() });
    return;
  }
  if (await visibleCount(page.getByText('新的创作', { exact: true })) > 0) {
    await clickExactText(page, '新的创作');
    await page.locator('textarea[placeholder="输入标题"]').first().waitFor({ state: 'visible', timeout: 15000 }).catch(() => undefined);
  }
  if (await visibleCount(page.locator('textarea[placeholder="输入标题"]')) === 0) {
    emitEvent('open_editor', 'failed', '小红书长文编辑器未打开', {}, { pageUrl: page.url() }, 'editor_not_found');
    throw new Error('Xiaohongshu long article editor did not open');
  }
  emitEvent('open_editor', 'succeeded', '已进入小红书长文编辑器', {}, { pageUrl: page.url() });
}

async function fillLongArticleEditor(page) {
  emitEvent('fill_content', 'running', '正在填写小红书长文标题和正文', {
    titleLength: Array.from(title).length,
    bodyLength: Array.from(body).length,
  });
  await policyFill(page.locator('textarea[placeholder="输入标题"]').first(), title, 'fill.long_article_title');
  const editor = page.locator('[contenteditable="true"]').first();
  await editor.waitFor({ state: 'visible', timeout: 15000 });
  await policyFill(editor, body, 'fill.long_article_body', { waitForDOM: true });
  emitEvent('fill_content', 'succeeded', '小红书长文标题和正文已填写');
}

async function waitForFinalSettings(page) {
  await waitForAnyText(page, ['图片编辑', '内容设置', '笔记预览'], 30000);
  await page.locator('input[placeholder*="标题"]').first().waitFor({ state: 'visible', timeout: 20000 });
}

async function fillFinalSettings(page) {
  emitEvent('fill_final_content', 'running', '正在填写小红书最终笔记标题和描述', {
    noteTitleLength: Array.from(platformPayload.noteTitle).length,
    captionLength: Array.from(platformPayload.caption).length,
    topicCount: platformPayload.topics.length,
  });
  const titleInput = page.locator('input[placeholder*="标题"]').first();
  await titleInput.waitFor({ state: 'visible', timeout: 15000 });
  await policyFill(titleInput, platformPayload.noteTitle, 'fill.note_title');

  const editor = await firstVisibleLocator(page.locator('[contenteditable="true"]'));
  if (!editor) {
    emitEvent('fill_final_content', 'failed', '未找到小红书最终笔记描述输入框', {}, { pageUrl: page.url() }, 'final_caption_editor_not_found');
    throw new Error('Xiaohongshu final caption editor was not found');
  }
  await policyFill(editor, buildFinalCaption(platformPayload.caption, platformPayload.topics), 'fill.note_caption', { waitForDOM: true });
  emitEvent('fill_final_content', 'succeeded', '小红书最终笔记标题和描述已填写');
}

async function applyTemplateIntent(page) {
  const intent = platformPayload.templateIntent;
  if (intent === 'auto') {
    emitEvent('select_template', 'skipped', '发布包选择自动模板，保留小红书当前默认模板', { intent });
    return;
  }

  const candidates = templateCandidatesByIntent[intent] || [];
  emitEvent('select_template', 'running', '正在按发布包主题选择小红书模板', { intent, candidates });
  const failures = [];
  for (const name of candidates) {
    try {
      const locator = await firstAttachedLocator(page.getByText(name, { exact: true }));
      if (!locator) {
        failures.push(`${name}:not_found`);
        continue;
      }
      await locator.waitFor({ state: 'visible', timeout: 3000 });
      await policyClick(locator, 'click.template', { waitForDOM: true });
      emitEvent('select_template', 'succeeded', `已选择小红书模板：${name}`, { intent, selectedTemplate: name });
      return;
    } catch (error) {
      failures.push(`${name}:${error.message}`);
    }
  }

  emitEvent('select_template', 'skipped', '未找到发布包主题对应的稳定模板，已保留平台默认模板', {
    intent,
    candidates,
    warnings: failures,
  }, { pageUrl: page.url() }, 'template_fallback');
}

async function applyCoverSettings(page) {
  emitEvent('apply_cover_settings', 'running', '正在应用小红书封面设置', {
    showAuthor: platformPayload.cover.showAuthor,
    showReadingInfo: platformPayload.cover.showReadingInfo,
  });

  try {
    await clickExactText(page, '封面设置', 5000);
  } catch (error) {
    if (platformPayload.cover.showAuthor || platformPayload.cover.showReadingInfo) {
      requireManualAction(
        'apply_cover_settings',
        '用户明确开启的封面设置无法应用，已停止最终发布',
        'cover_settings_not_applied',
        { warning: error.message },
        page,
      );
    }
    emitEvent('apply_cover_settings', 'skipped', '小红书封面设置入口不可用，已保留平台默认封面', {
      warning: error.message,
    }, { pageUrl: page.url() }, 'cover_settings_unavailable');
    return;
  }

  const warnings = [];
  try {
    await setLabeledSwitch(page, '作者', platformPayload.cover.showAuthor);
    if (platformPayload.cover.showAuthor && platformPayload.cover.authorName) {
      await fillCoverAuthorName(page, platformPayload.cover.authorName);
    }
  } catch (error) {
    warnings.push(`author:${error.message}`);
  }

  try {
    await setLabeledSwitch(page, '字数和时长', platformPayload.cover.showReadingInfo);
  } catch (error) {
    warnings.push(`reading_info:${error.message}`);
  }

  if (warnings.length > 0) {
    if (platformPayload.cover.showAuthor || platformPayload.cover.showReadingInfo) {
      requireManualAction(
        'apply_cover_settings',
        '用户明确开启的部分封面设置无法应用，已停止最终发布',
        'cover_settings_partial_failure',
        { warnings },
        page,
      );
    }
    emitEvent('apply_cover_settings', 'skipped', '部分封面选项无法稳定应用，已保留对应平台默认值', {
      warnings,
    }, { pageUrl: page.url() }, 'cover_settings_partial_fallback');
    return;
  }
  emitEvent('apply_cover_settings', 'succeeded', '小红书封面设置已应用', {
    showAuthor: platformPayload.cover.showAuthor,
    authorName: platformPayload.cover.showAuthor ? platformPayload.cover.authorName : '',
    showReadingInfo: platformPayload.cover.showReadingInfo,
  });
}

async function applyContentDeclaration(page) {
  const declaration = platformPayload.contentDeclaration;
  if (declaration.type === 'none') {
    emitEvent('apply_content_declaration', 'skipped', '发布包未选择内容类型声明', { declarationType: declaration.type });
    return;
  }

  emitEvent('apply_content_declaration', 'running', '正在应用小红书内容类型声明', {
    declarationType: declaration.type,
    source: declaration.source || '',
  });
  try {
    await clickExactText(page, '添加内容类型声明', 5000);
    const declarationText = declarationTextByType[declaration.type];
    if (declaration.type === 'content_source') {
      const declarationOption = await waitForVisibleExactText(page, declarationText, 5000);
      if (!declarationOption) {
        throw new Error(`Visible text was not found: ${declarationText}`);
      }
      await actionPolicy.hover('hover.content_declaration', declarationOption, {
        kind: SemanticActionKind.OPTION_SELECTION,
        waitForDOMBeforeClick: false,
        waitForDOM: false,
        settleMs: 0,
      });
      if (!await waitForVisibleExactText(page, contentSourceText[declaration.source], 1500)) {
        await policyClick(declarationOption, 'click.content_declaration', { waitForDOM: true });
      }
      await clickExactText(page, contentSourceText[declaration.source], 5000);
    } else {
      await clickExactText(page, declarationText, 5000);
    }
    emitEvent('apply_content_declaration', 'succeeded', '小红书内容类型声明已应用', {
      declarationType: declaration.type,
      source: declaration.source || '',
    });
  } catch (error) {
    requireManualAction(
      'apply_content_declaration',
      '用户明确选择的内容类型声明无法应用，已停止最终发布',
      'content_declaration_not_applied',
      { declarationType: declaration.type, source: declaration.source || '', warning: error.message },
      page,
    );
  }
}

async function applyVisibility(page) {
  const visibility = platformPayload.visibility;
  const targetText = visibilityTextByValue[visibility];
  emitEvent('apply_visibility', 'running', '正在应用小红书可见范围', { visibility, targetText });
  try {
    const currentText = await currentVisibilityText(page);
    if (!currentText) {
      throw new Error('visibility control was not found');
    }
    if (currentText !== targetText) {
      await clickExactText(page, currentText, 5000);
      await clickExactText(page, targetText, 5000);
    }
    emitEvent('apply_visibility', 'succeeded', `小红书可见范围已设置为：${targetText}`, { visibility, targetText });
  } catch (error) {
    if (visibility === 'public') {
      emitEvent('apply_visibility', 'skipped', '无法稳定确认公开可见设置，已保留平台默认值', {
        visibility,
        warning: error.message,
      }, { pageUrl: page.url() }, 'visibility_public_fallback');
      return;
    }
    requireManualAction(
      'apply_visibility',
      '用户明确选择的非公开可见范围无法应用，已停止最终发布',
      'visibility_not_applied',
      { visibility, targetText, warning: error.message },
      page,
    );
  }
}

async function applyPermissions(page) {
  const settings = [
    { key: 'allowRemix', label: '允许合拍', value: platformPayload.allowRemix },
    { key: 'allowCopy', label: '允许正文复制', value: platformPayload.allowCopy },
  ].filter((item) => typeof item.value === 'boolean');

  if (settings.length === 0) {
    emitEvent('apply_permissions', 'skipped', '旧发布包未声明互动权限，已保留平台默认值');
    return;
  }

  emitEvent('apply_permissions', 'running', '正在应用小红书互动权限', {
    allowRemix: platformPayload.allowRemix,
    allowCopy: platformPayload.allowCopy,
  });
  const applied = [];
  const warnings = [];
  for (const setting of settings) {
    try {
      await setLabeledSwitch(page, setting.label, setting.value);
      applied.push(setting.key);
    } catch (error) {
      warnings.push(`${setting.key}:${error.message}`);
    }
  }

  if (warnings.length > 0) {
    requireManualAction(
      'apply_permissions',
      '用户确认的互动权限无法完整应用，已停止最终发布',
      'permissions_not_applied',
      { applied, warnings },
      page,
    );
  }
  emitEvent('apply_permissions', 'succeeded', '小红书互动权限已应用', { applied });
}

async function clickPublish(page) {
  emitEvent('submit_publish', 'running', '正在提交小红书长文发布');
  const beforeURL = page.url();
  await actionPolicy.press('press.escape', 'Escape', {
    kind: SemanticActionKind.CONFIRMATION,
    waitForDOM: false,
    settleMs: 0,
  }).catch(() => undefined);
  await page.evaluate(() => {
    if (document.activeElement instanceof HTMLElement) {
      document.activeElement.blur();
    }
  }).catch(() => undefined);

  const publishPage = page.locator('.publish-page').first();
  const nestedScrollDelta = await publishPage.evaluate((element) => Math.max(0, element.scrollHeight - element.scrollTop - element.clientHeight)).catch(() => 0);
  if (nestedScrollDelta > 0 && await publishPage.isVisible().catch(() => false)) {
    await actionPolicy.scrollTarget('scroll.publish_settings', publishPage, nestedScrollDelta, {
      waitForDOMBeforeClick: false,
      waitForDOM: false,
      settleMs: 0,
    });
  } else {
    const pageScrollDelta = await page.evaluate(() => Math.max(0, document.body.scrollHeight - window.scrollY - window.innerHeight));
    if (pageScrollDelta > 0) {
      await actionPolicy.scroll('scroll.publish_page', pageScrollDelta, { settleMs: 0 });
    }
  }
  await actionPolicy.settle({ settleMs: 0, waitForDOM: true, domStableMs: 350, domStableTimeoutMs: 3000 });

  const publishAction = await findPublishAction(page);
  if (!publishAction) {
    emitEvent('submit_publish', 'failed', '未找到可确认的小红书最终发布控件', {}, {
      pageUrl: page.url(),
    }, 'publish_action_not_found', 'Xiaohongshu final publish action was not found');
    throw new Error('Xiaohongshu final publish action was not found');
  }
  const clickTarget = publishAction.target;
  await policyClick(publishAction.locator, 'click.publish', {
    kind: SemanticActionKind.FINAL_SUBMISSION,
    waitForDOM: true,
  });
  await page.waitForLoadState('networkidle', { timeout: 15000 }).catch(() => undefined);
  const outcome = await waitForPublishOutcome(page, beforeURL, clickTarget);
  emitEvent('submit_publish', outcome.status === 'submitted_pending_verification' ? 'manual_required' : 'succeeded', outcome.message, {
    outcomeStatus: outcome.status,
  }, { pageUrl: page.url() });
  return outcome;
}

async function findPublishAction(page) {
  const locators = [
    page.getByRole('button', { name: '发布', exact: true }).last(),
    page.getByText('发布', { exact: true }).last(),
  ];

  for (const locator of locators) {
    if (await waitVisible(locator, 3000) && await isReasonablePublishAction(locator)) {
      return { locator, target: await locatorTarget(locator, 'selector') };
    }
  }

  const handle = await page.evaluateHandle(() => {
    const isVisible = (element) => {
      const style = window.getComputedStyle(element);
      const rect = element.getBoundingClientRect();
      return style.visibility !== 'hidden'
        && style.display !== 'none'
        && rect.width > 0
        && rect.height > 0;
    };
    const textParents = [];
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const node = walker.currentNode;
      if (node.textContent?.trim() === '发布' && node.parentElement) {
        textParents.push(node.parentElement);
      }
    }
    const candidates = Array.from(new Set([
      ...textParents,
      ...Array.from(document.querySelectorAll('button, [role="button"], a, span, div'))
        .filter((element) => element.textContent?.trim() === '发布'),
    ]))
      .filter((element) => isVisible(element))
      .map((element) => {
        const action = element.closest('button, [role="button"], a') || element;
        const rect = action.getBoundingClientRect();
        return { action, bottom: rect.bottom, area: rect.width * rect.height, rect: { x: rect.x, y: rect.y, width: rect.width, height: rect.height } };
      })
      .filter((item) => item.area > 0 && item.rect.y > window.innerHeight * 0.55 && item.rect.width <= 260 && item.rect.height <= 90)
      .sort((left, right) => right.bottom - left.bottom || right.area - left.area);
    return candidates[0]?.action || null;
  });
  const element = handle.asElement();
  if (element) {
    return { locator: element, target: await locatorTarget(element, 'dom-text') };
  }

  return null;
}

async function waitVisible(locator, timeout) {
  try {
    await locator.waitFor({ state: 'visible', timeout });
    return true;
  } catch {
    return false;
  }
}

async function isReasonablePublishAction(locator) {
  const box = await locator.boundingBox().catch(() => null);
  if (!box) {
    return false;
  }
  return box.y > 500 && box.width <= 260 && box.height <= 90;
}

async function locatorTarget(locator, method) {
  const box = await locator.boundingBox().catch(() => null);
  if (!box) {
    return { method };
  }
  return {
    method,
    x: Math.round(box.x + box.width / 2),
    y: Math.round(box.y + box.height / 2),
    width: Math.round(box.width),
    height: Math.round(box.height),
  };
}

async function waitForPublishOutcome(page, beforeURL, clickTarget) {
  emitEvent('capture_result', 'running', '正在捕捉小红书发布结果');
  const deadline = Date.now() + 30000;
  let lastStatus = await pageStatus(page);
  while (Date.now() < deadline) {
    lastStatus = await pageStatus(page);
    const bodyText = lastStatus.bodyText || '';
    const successText = firstIncluded(bodyText, [
      '发布成功',
      '发布完成',
      '提交成功',
      '笔记已发布',
      '发布成功，请等待审核',
      '发布成功，待审核',
      '审核中',
      '已提交审核',
      '提交审核成功',
    ]);
    if (successText) {
      emitEvent('capture_result', 'succeeded', '小红书已返回提交成功提示', { matchedText: successText }, { pageUrl: lastStatus.pageUrl });
      return {
        status: 'published',
        message: `小红书已确认提交：${successText}`,
        beforeURL,
        afterURL: lastStatus.pageUrl,
        clickTarget,
        matchedText: successText,
      };
    }

    const blockingText = firstIncluded(bodyText, [
      '发布失败',
      '提交失败',
      '请完成验证',
      '验证码',
      '账号异常',
      '内容不能为空',
      '标题不能为空',
      '请添加正文',
      '请填写标题',
      '请稍后重试',
    ]);
    if (blockingText) {
      emitEvent('capture_result', 'manual_required', `小红书发布被页面阻断：${blockingText}`, { matchedText: blockingText }, { pageUrl: lastStatus.pageUrl }, 'platform_blocked');
      throw new Error(`Xiaohongshu publish was blocked: ${blockingText}`);
    }

    const leftEditor = lastStatus.pageUrl !== beforeURL && !bodyText.includes('内容设置') && !bodyText.includes('更多设置');
    if (leftEditor) {
      emitEvent('capture_result', 'succeeded', '已离开小红书发布设置页，平台已接收提交', {}, { pageUrl: lastStatus.pageUrl });
      return {
        status: 'published',
        message: '已点击小红书发布按钮并离开编辑页，平台已接收提交。',
        beforeURL,
        afterURL: lastStatus.pageUrl,
        clickTarget,
        leftEditor: true,
      };
    }

    await page.waitForTimeout(1000);
  }

  const stillOnFinalSettings = (lastStatus.bodyText || '').includes('内容设置')
    && (lastStatus.bodyText || '').includes('更多设置')
    && (lastStatus.bodyText || '').includes('暂存离开');
  emitEvent('capture_result', 'manual_required', '小红书未返回明确成功提示，需要人工核对', {
    stillOnFinalSettings,
  }, { pageUrl: lastStatus.pageUrl }, 'pending_verification');
  return {
    status: 'submitted_pending_verification',
    message: stillOnFinalSettings
      ? '已尝试点击小红书发布按钮，但页面仍停留在发布设置页，未检测到平台确认提交，请人工核对。'
      : '已尝试点击小红书发布按钮，但未检测到明确成功提示，请人工核对。',
    beforeURL,
    afterURL: lastStatus.pageUrl,
    clickTarget,
    stillOnFinalSettings,
  };
}

function emitEvent(stage, status, message, details = {}, evidence = {}, errorCode = '', errorMessage = '') {
  const titleText = stageTitle(stage);
  console.log(JSON.stringify({
    type: 'event',
    stage,
    nodeId: stage,
    status,
    title: titleText,
    message: message || titleText,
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

function requireManualAction(stage, message, errorCode, details, page) {
  emitEvent(stage, 'manual_required', message, details, { pageUrl: page.url() }, errorCode, message);
  throw new ManualRequiredError(message, stage, errorCode, {
    ...details,
    stoppedBeforeSubmit: true,
  });
}

function stageTitle(stage) {
  return ({
    load_browser_profile: '加载浏览器登录态',
    check_login_state: '检查账号登录态',
    open_editor: '打开发布编辑器',
    fill_content: '填写发布内容',
    fill_final_content: '填写最终笔记内容',
    select_template: '选择排版模板',
    apply_cover_settings: '应用封面设置',
    apply_content_declaration: '应用内容类型声明',
    apply_visibility: '应用可见范围',
    apply_permissions: '应用互动权限',
    platform_precheck: '平台发布前校验',
    submit_publish: '提交发布',
    capture_result: '捕捉发布结果',
  })[stage] || stage;
}

function firstIncluded(value, candidates) {
  return candidates.find((item) => value.includes(item)) || '';
}

async function clickExactText(page, text, timeout = 15000) {
  const locator = await waitForVisibleExactText(page, text, timeout);
  if (!locator) {
    throw new Error(`Visible text was not found: ${text}`);
  }
  await policyClick(locator, 'click.exact_text', {
    kind: ['一键排版', '新的创作'].includes(text)
      ? SemanticActionKind.NAVIGATION
      : text === '下一步'
        ? SemanticActionKind.CONFIRMATION
        : SemanticActionKind.OPTION_SELECTION,
    waitForDOM: true,
  });
}

async function policyClick(locator, actionName, options = {}) {
  return actionPolicy.click(actionName, locator, {
    allowLocatorFallback: true,
    ...options,
  });
}

async function policyFill(locator, value, actionName, options = {}) {
  return actionPolicy.fill(actionName, locator, value, {
    allowLocatorFallback: true,
    waitForDOMBeforeClick: false,
    ...options,
  });
}

async function waitForVisibleExactText(page, text, timeout) {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    const locator = await firstVisibleLocator(page.getByText(text, { exact: true }));
    if (locator) {
      return locator;
    }
    await page.waitForTimeout(250);
  }
  return null;
}

async function waitForAnyText(page, values, timeout) {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    for (const value of values) {
      if (await visibleCount(page.getByText(value, { exact: true })) > 0) {
        return;
      }
    }
    await page.waitForTimeout(500);
  }
  throw new Error(`Timed out waiting for one of: ${values.join(', ')}`);
}

async function visibleCount(locator) {
  const count = await locator.count().catch(() => 0);
  let visible = 0;
  for (let index = 0; index < count; index += 1) {
    if (await locator.nth(index).isVisible().catch(() => false)) {
      visible += 1;
    }
  }
  return visible;
}

async function firstVisibleLocator(locator) {
  const count = await locator.count().catch(() => 0);
  for (let index = 0; index < count; index += 1) {
    const candidate = locator.nth(index);
    if (await candidate.isVisible().catch(() => false)) {
      return candidate;
    }
  }
  return null;
}

async function firstAttachedLocator(locator) {
  const count = await locator.count().catch(() => 0);
  return count > 0 ? locator.first() : null;
}

async function currentVisibilityText(page) {
  const knownValues = [
    '公开可见',
    '仅自己可见',
    '仅互关好友可见',
    '只给谁看',
    '不给谁看',
  ];
  for (const text of knownValues) {
    if (await firstVisibleLocator(page.getByText(text, { exact: true }))) {
      return text;
    }
  }
  return '';
}

async function setLabeledSwitch(page, label, desired) {
  const labelLocator = await waitForVisibleExactText(page, label, 5000);
  if (!labelLocator) {
    throw new Error(`setting label was not found: ${label}`);
  }

  let scope = labelLocator;
  for (let depth = 0; depth < 5; depth += 1) {
    const checkbox = scope.locator('input[type="checkbox"]').first();
    if (await checkbox.count().catch(() => 0)) {
      const current = await checkbox.isChecked().catch(() => null);
      if (current === desired) {
        return;
      }
      if (await checkbox.isDisabled().catch(() => false)) {
        throw new Error(`${label} switch is disabled`);
      }
      await actionPolicy.run('set.checkbox.compatibility_fallback', () => checkbox.setChecked(desired, { force: true }), { waitForDOM: true });
      if (await checkbox.isChecked().catch(() => null) !== desired) {
        throw new Error(`${label} switch did not retain requested value`);
      }
      return;
    }

    const roleSwitch = scope.locator('[role="switch"]').first();
    if (await roleSwitch.count().catch(() => 0)) {
      const current = (await roleSwitch.getAttribute('aria-checked')) === 'true';
      if (current === desired) {
        return;
      }
      if (await roleSwitch.getAttribute('aria-disabled') === 'true') {
        throw new Error(`${label} switch is disabled`);
      }
      await policyClick(roleSwitch, 'click.switch', { waitForDOM: true });
      const changed = (await roleSwitch.getAttribute('aria-checked')) === 'true';
      if (changed !== desired) {
        throw new Error(`${label} switch did not retain requested value`);
      }
      return;
    }
    scope = scope.locator('..');
  }
  throw new Error(`switch control was not found for: ${label}`);
}

async function fillCoverAuthorName(page, value) {
  const directCandidates = [
    page.locator('input[placeholder="请输入作者信息"]'),
    page.locator('textarea[placeholder="请输入作者信息"]'),
    page.locator('[contenteditable="true"][data-placeholder="请输入作者信息"]'),
    page.locator('[contenteditable="true"][aria-label="请输入作者信息"]'),
  ];
  for (const candidates of directCandidates) {
    const editable = await firstVisibleLocator(candidates);
    if (editable) {
      await policyFill(editable, value, 'fill.cover_author');
      return;
    }
  }

  const placeholder = await waitForVisibleExactText(page, '请输入作者信息', 3000);
  if (!placeholder) {
    throw new Error('cover author placeholder was not found');
  }
  const editableAncestor = placeholder.locator('xpath=ancestor-or-self::*[@contenteditable="true" or self::input or self::textarea][1]');
  if (await editableAncestor.count().catch(() => 0)) {
    await policyFill(editableAncestor, value, 'fill.cover_author');
    return;
  }
  throw new Error('cover author editable control was not found');
}

function buildFinalCaption(caption, topics) {
  const topicLine = topics.map((topic) => `#${topic}`).join(' ');
  if (!topicLine) {
    return caption;
  }
  if (!caption) {
    return topicLine;
  }
  return `${caption}\n\n${topicLine}`;
}

function parsePlatformPayload(raw) {
  let value;
  try {
    value = JSON.parse(raw);
  } catch (error) {
    throw new Error(`Invalid --platform-payload-json: ${error.message}`);
  }
  if (!value || typeof value !== 'object' || Array.isArray(value)) {
    throw new Error('Invalid --platform-payload-json: expected an object');
  }

  const noteTitle = stringField(value, 'noteTitle');
  const caption = stringField(value, 'caption');
  if (!noteTitle.trim()) {
    throw new Error('Xiaohongshu noteTitle is required');
  }
  if (Array.from(noteTitle).length > 20) {
    throw new Error('Xiaohongshu noteTitle must not exceed 20 characters');
  }
  if (Array.from(caption).length > 1000) {
    throw new Error('Xiaohongshu caption must not exceed 1000 characters');
  }
  if (!Array.isArray(value.topics) || value.topics.some((item) => typeof item !== 'string')) {
    throw new Error('Xiaohongshu topics must be a string array');
  }
  const topics = normalizeTopics(value.topics);
  if (Array.from(buildFinalCaption(caption, topics)).length > 1000) {
    throw new Error('Xiaohongshu caption and topics must not exceed 1000 characters combined');
  }

  const templateIntent = stringField(value, 'templateIntent');
  if (!['auto', 'minimal', 'literary', 'structured', 'notebook', 'visual'].includes(templateIntent)) {
    throw new Error(`Unsupported Xiaohongshu templateIntent: ${templateIntent}`);
  }
  const cover = objectField(value, 'cover');
  const authorName = stringField(cover, 'authorName');
  if (Array.from(authorName).length > 20) {
    throw new Error('Xiaohongshu cover authorName must not exceed 20 characters');
  }

  const contentDeclaration = objectField(value, 'contentDeclaration');
  const declarationType = stringField(contentDeclaration, 'type');
  if (!['none', 'fictional_entertainment', 'ai_generated', 'marketing', 'content_source'].includes(declarationType)) {
    throw new Error(`Unsupported Xiaohongshu content declaration: ${declarationType}`);
  }
  const source = contentDeclaration.source == null ? '' : stringField(contentDeclaration, 'source');
  if (declarationType === 'content_source' && !['self_created', 'reposted'].includes(source)) {
    throw new Error(`Unsupported Xiaohongshu content source: ${source}`);
  }

  const visibility = stringField(value, 'visibility');
  if (!['public', 'private', 'mutual'].includes(visibility)) {
    throw new Error(`Unsupported Xiaohongshu visibility: ${visibility}`);
  }
  const allowRemix = optionalBooleanField(value, 'allowRemix');
  const allowCopy = optionalBooleanField(value, 'allowCopy');

  return {
    noteTitle,
    caption,
    topics,
    templateIntent,
    cover: {
      showAuthor: booleanField(cover, 'showAuthor'),
      authorName,
      showReadingInfo: booleanField(cover, 'showReadingInfo'),
    },
    contentDeclaration: { type: declarationType, source },
    visibility,
    allowRemix,
    allowCopy,
  };
}

function normalizeTopics(topics) {
  const seen = new Set();
  const result = [];
  for (const item of topics) {
    const topic = item.trim().replace(/^#+/, '').replace(/\s+/g, '');
    if (!topic || seen.has(topic)) {
      continue;
    }
    seen.add(topic);
    result.push(topic);
    if (result.length === 5) {
      break;
    }
  }
  return result;
}

function objectField(value, key) {
  const field = value[key];
  if (!field || typeof field !== 'object' || Array.isArray(field)) {
    throw new Error(`Xiaohongshu platform payload field ${key} must be an object`);
  }
  return field;
}

function stringField(value, key) {
  if (typeof value[key] !== 'string') {
    throw new Error(`Xiaohongshu platform payload field ${key} must be a string`);
  }
  return value[key];
}

function booleanField(value, key) {
  if (typeof value[key] !== 'boolean') {
    throw new Error(`Xiaohongshu platform payload field ${key} must be a boolean`);
  }
  return value[key];
}

function optionalBooleanField(value, key) {
  if (value[key] == null) {
    return null;
  }
  return booleanField(value, key);
}

async function saveScreenshot(page, prefix) {
  const file = path.join(screenshotDir, `${prefix}-${Date.now()}.png`);
  await page.screenshot({ path: file, fullPage: true });
  return file;
}

async function saveNetworkCapture(events, identity) {
  const file = path.join(screenshotDir, `xhs-publish-network-${Date.now()}.json`);
  await writeFile(file, JSON.stringify({ identity, events }, null, 2), 'utf8');
  return file;
}

async function pageStatus(page) {
  return {
    title: await page.title().catch(() => ''),
    pageUrl: page.url(),
    bodyText: await page.locator('body').innerText({ timeout: 3000 }).catch(() => ''),
  };
}

function createNetworkCapture(page) {
  const events = [];
  const pending = new Set();
  page.on('response', (response) => {
    const task = captureNetworkResponse(response, events).catch(() => undefined);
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

async function captureNetworkResponse(response, events) {
  const url = response.url();
  if (!isXiaohongshuResponse(url)) {
    return;
  }
  const request = response.request();
  const method = request.method();
  const status = response.status();
  const contentType = response.headers()['content-type'] || '';
  const urlInteresting = /api|note|publish|post|item|creator|edith|sns|submit|create|web\/v/i.test(url);
  if (!urlInteresting && !/json/i.test(contentType)) {
    return;
  }

  const bodyText = await response.text().catch(() => '');
  if (!bodyText || bodyText.length > 250000) {
    return;
  }

  let parsed = null;
  if (/^\s*[\[{]/.test(bodyText)) {
    parsed = JSON.parse(bodyText);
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
    requestPostDataSample: requestPostData ? requestPostData.slice(0, 2000) : '',
    bodySample: bodyText.slice(0, 3000),
  });
  if (events.length > 120) {
    events.splice(0, events.length - 120);
  }
}

function isXiaohongshuResponse(value) {
  try {
    const host = new URL(value).hostname;
    return /(^|\.)xiaohongshu\.com$|(^|\.)xhscdn\.com$/.test(host);
  } catch {
    return false;
  }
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
  if (/^(noteid|itemid|publishid|postid|opusid|objectid|contentid|taskid|noteids|itemids)$/.test(normalized)) {
    return true;
  }
  if (normalized === 'id') {
    return pathParts.some((item) => /note|item|publish|post|opus|object|content|task|data/i.test(item));
  }
  return false;
}

function isCandidateIDValue(value) {
  if (value.length < 6 || value.length > 80) {
    return false;
  }
  return /^[A-Za-z0-9_-]+$/.test(value);
}

function inferPublishIdentity(events, publishOutcome, pageUrl) {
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
          score: scoreIDCandidate(candidate, event.url),
        });
      }
    }
  }
  const candidates = [...deduped.values()].sort((left, right) => right.score - left.score).slice(0, 20);
  const best = candidates[0] || null;
  const note = candidates.find((candidate) => /note/i.test(`${candidate.key}.${candidate.path}.${candidate.url}`)) || null;
  const externalId = best?.value || '';
  const externalUrl = note?.value ? `https://www.xiaohongshu.com/explore/${note.value}` : '';
  return {
    externalId,
    externalUrl,
    inferredFrom: best ? { key: best.key, path: best.path, url: best.url, score: best.score } : null,
    noteIdCandidate: note ? { key: note.key, path: note.path, value: note.value, url: note.url, score: note.score } : null,
    pageUrl,
    publishOutcomeStatus: publishOutcome.status,
    candidates,
  };
}

function scoreIDCandidate(candidate, url) {
  const target = `${candidate.key}.${candidate.path}.${url}`.toLowerCase();
  let score = 0;
  if (/note[_-]?id|noteid/.test(target)) score += 100;
  if (/item[_-]?id|itemid/.test(target)) score += 75;
  if (/publish[_-]?id|publishid/.test(target)) score += 60;
  if (/post[_-]?id|postid|opus[_-]?id|opusid/.test(target)) score += 55;
  if (/task[_-]?id|taskid/.test(target)) score += 35;
  if (/\/web_api\/sns\/v2\/note/i.test(url) && candidate.path === 'data.id') score += 120;
  if (/publish|note|post|item|submit|create/.test(url)) score += 20;
  if (candidate.key.toLowerCase() === 'id') score -= 15;
  if (/user|avatar|image|file|upload|material|template/.test(target)) score -= 40;
  return score;
}

async function importPlaywright() {
  try {
    const mod = await import('playwright');
    return mod.default ?? mod;
  } catch (firstError) {
    const frontendModule = path.resolve(scriptDir, '..', 'frontend', 'node_modules', 'playwright', 'index.js');
    try {
      const mod = await import(pathToFileURL(frontendModule).href);
      return mod.default ?? mod;
    } catch {
      throw firstError;
    }
  }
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
