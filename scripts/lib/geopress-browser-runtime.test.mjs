import assert from 'node:assert/strict';
import { chmod, mkdtemp, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import {
  DEFAULT_BROWSER_PERSONA,
  LINUX_HOME_BROWSER_PERSONA,
  acquireBrowserProfileLease,
  launchPersistentBrowserContext,
  resolveBrowserRuntimePolicy,
  resolveBrowserUserAgent,
  resolveCustomChromiumArgs,
} from './geopress-browser-runtime.mjs';

test('uses the browser-native user agent when no override is configured', () => {
  assert.equal(resolveBrowserUserAgent({ environment: {} }), '');
});

test('uses the global browser user agent override', () => {
  assert.equal(
    resolveBrowserUserAgent({ environment: { GEOPRESS_BROWSER_USER_AGENT: ' global-ua ' } }),
    'global-ua',
  );
});

test('prefers command line and platform overrides over the global override', () => {
  const environment = { GEOPRESS_BROWSER_USER_AGENT: 'global-ua' };

  assert.equal(
    resolveBrowserUserAgent({ platformUserAgent: 'platform-ua', environment }),
    'platform-ua',
  );
  assert.equal(
    resolveBrowserUserAgent({
      commandLineUserAgent: 'cli-ua',
      platformUserAgent: 'platform-ua',
      environment,
    }),
    'cli-ua',
  );
});

test('forces the fingerprint engine and Linux desktop host policy by default', () => {
  const policy = resolveBrowserRuntimePolicy({
    environment: {},
    hostPlatform: 'linux',
    hostArchitecture: 'x64',
  });

  assert.equal(policy.persona, DEFAULT_BROWSER_PERSONA);
  assert.equal(policy.engineID, 'fingerprint_desktop_chromium');
  assert.equal(policy.launchOptions.headless, false);
  assert.equal(policy.launchOptions.viewport, undefined);
  assert.equal(policy.launchOptions.userAgent, undefined);
  assert.equal(policy.launchOptions.args, undefined);
  assert.equal(policy.descriptor.personaRole, 'host_policy');
  assert.equal(policy.descriptor.browserSource, 'pinned_fingerprint_artifact');
});

test('passes only required sandbox flags to the fingerprint engine', () => {
  const policy = resolveBrowserRuntimePolicy({
    environment: { GEOPRESS_CHROMIUM_NO_SANDBOX: 'true' },
    hostPlatform: 'linux',
    hostArchitecture: 'x64',
  });

  assert.deepEqual(policy.launchOptions.args, [
    '--no-sandbox',
    '--disable-setuid-sandbox',
  ]);
});

test('passes bounded custom Chromium flags without exposing their values in the descriptor', () => {
  const policy = resolveBrowserRuntimePolicy({
    environment: {
      GEOPRESS_CHROMIUM_ARGS_JSON: JSON.stringify([
        '--custom-browser-config=/run/geopress/browser-policy.json',
        '--custom-browser-feature=enabled',
      ]),
    },
    hostPlatform: 'linux',
    hostArchitecture: 'x64',
  });

  assert.deepEqual(policy.launchOptions.args, [
    '--custom-browser-config=/run/geopress/browser-policy.json',
    '--custom-browser-feature=enabled',
  ]);
  assert.equal(policy.descriptor.customChromiumArgsSource, 'environment');
  assert.equal(policy.descriptor.customChromiumArgCount, 2);
  assert.equal(JSON.stringify(policy.descriptor).includes('browser-policy.json'), false);
});

test('prefers command-line custom Chromium flags over the worker environment', () => {
  const result = resolveCustomChromiumArgs({
    commandLine: { 'chromium-args-json': '["--from-command-line"]' },
    environment: { GEOPRESS_CHROMIUM_ARGS_JSON: '["--from-environment"]' },
  });

  assert.deepEqual(result.args, ['--from-command-line']);
  assert.equal(result.source, 'command_line');
});

test('rejects malformed and runtime-owned custom Chromium flags', () => {
  assert.throws(
    () => resolveCustomChromiumArgs({ environment: { GEOPRESS_CHROMIUM_ARGS_JSON: 'not-json' } }),
    (error) => error?.code === 'invalid_chromium_args_json',
  );
  assert.throws(
    () => resolveCustomChromiumArgs({ environment: { GEOPRESS_CHROMIUM_ARGS_JSON: '["--user-data-dir=/tmp/other"]' } }),
    (error) => error?.code === 'chromium_arg_conflict' && error?.details?.argument === '--user-data-dir',
  );
  assert.throws(
    () => resolveCustomChromiumArgs({ environment: { GEOPRESS_CHROMIUM_ARGS_JSON: '["--fingerprint=42"]' } }),
    (error) => error?.code === 'chromium_arg_conflict' && error?.details?.argument === '--fingerprint',
  );
  assert.throws(
    () => resolveCustomChromiumArgs({ environment: { GEOPRESS_CHROMIUM_ARGS_JSON: '["positional-value"]' } }),
    (error) => error?.code === 'invalid_chromium_arg',
  );
});

test('rejects stock Chromium instead of silently falling back', () => {
  assert.throws(
    () => resolveBrowserRuntimePolicy({
      environment: { GEOPRESS_BROWSER_ENGINE: 'stock_chromium' },
      hostPlatform: 'linux',
      hostArchitecture: 'x64',
    }),
    (error) => error?.code === 'fingerprint_browser_required',
  );
});

test('rejects headless mode instead of weakening the fingerprint runtime', () => {
  assert.throws(
    () => resolveBrowserRuntimePolicy({
      environment: { GEOPRESS_BROWSER_HEADLESS: 'true' },
      hostPlatform: 'linux',
      hostArchitecture: 'x64',
    }),
    (error) => error?.code === 'fingerprint_browser_headed_required',
  );
});

test('keeps the Linux persona as a host policy until identity materialization', () => {
  const policy = resolveBrowserRuntimePolicy({
    environment: {
      GEOPRESS_BROWSER_PERSONA: LINUX_HOME_BROWSER_PERSONA,
    },
    hostPlatform: 'linux',
    hostArchitecture: 'x64',
  });

  assert.equal(policy.launchOptions.headless, false);
  assert.equal(policy.launchOptions.viewport, undefined);
  assert.equal(policy.descriptor.locale, 'zh-CN');
  assert.equal(policy.descriptor.timezoneId, 'Asia/Shanghai');
  assert.equal(policy.launchOptions.userAgent, undefined);
});

test('rejects the Linux home persona on a non-Linux worker', () => {
  assert.throws(
    () => resolveBrowserRuntimePolicy({
      environment: { GEOPRESS_BROWSER_PERSONA: LINUX_HOME_BROWSER_PERSONA },
      hostPlatform: 'win32',
      hostArchitecture: 'x64',
    }),
    (error) => error?.code === 'browser_persona_host_mismatch',
  );
});

test('rejects legacy and unsupported personas', () => {
  assert.throws(
    () => resolveBrowserRuntimePolicy({
      environment: { GEOPRESS_BROWSER_PERSONA: 'cn_home_windows_desktop' },
      hostPlatform: 'linux',
      hostArchitecture: 'x64',
    }),
    (error) => error?.code === 'unsupported_browser_persona',
  );
});

test('allows only one owner for a browser profile lease', async () => {
  const tempDir = await mkdtemp(path.join(os.tmpdir(), 'geopress-browser-runtime-'));
  const profileDir = path.join(tempDir, 'profile');
  try {
    const first = await acquireBrowserProfileLease({ profileDir, purpose: 'login' });
    await assert.rejects(
      acquireBrowserProfileLease({ profileDir, purpose: 'publish' }),
      (error) => error?.status === 'profile_in_use' && error?.owner?.purpose === 'login',
    );
    await first.release();

    const second = await acquireBrowserProfileLease({ profileDir, purpose: 'publish' });
    await second.release();
  } finally {
    await rm(tempDir, { recursive: true, force: true });
  }
});

test('managed context releases its profile lease after context close', async () => {
  const tempDir = await mkdtemp(path.join(os.tmpdir(), 'geopress-browser-context-'));
  const profileDir = path.join(tempDir, 'profile');
  const executable = path.join(tempDir, 'chrome');
  const launches = [];
  let closeCount = 0;
  const playwright = {
    chromium: {
      async launchPersistentContext(actualProfileDir, options) {
        launches.push({ actualProfileDir, options });
        return { close: async () => { closeCount += 1; } };
      },
    },
  };

  try {
    await writeFile(executable, '#!/bin/sh\nexit 0\n');
    await chmod(executable, 0o755);
    const runtimePolicy = resolveBrowserRuntimePolicy({
      commandLine: { 'workspace-id': 'wks_1', 'account-id': 'acc_1' },
      environment: {
        GEOPRESS_FINGERPRINT_CHROMIUM_PATH: executable,
        GEOPRESS_BROWSER_IDENTITY_SECRET: 'identity-secret-with-enough-bytes',
      },
      hostPlatform: 'linux',
      hostArchitecture: 'x64',
    });
    const managed = await launchPersistentBrowserContext({
      playwright,
      profileDir,
      purpose: 'account_metadata',
      runtimePolicy,
    });
    assert.equal(launches.length, 1);
    assert.equal(launches[0].actualProfileDir, profileDir);
    assert.equal(managed.descriptor.purpose, 'account_metadata');
    assert.equal(managed.descriptor.fingerprintConfigured, true);
    assert.equal(managed.descriptor.surfaceCohortSource, 'browser_identity_group');
    await managed.close();
    await managed.close();
    assert.equal(closeCount, 1);

    const next = await acquireBrowserProfileLease({ profileDir, purpose: 'content_metadata' });
    await next.release();
  } finally {
    await rm(tempDir, { recursive: true, force: true });
  }
});

test('composes fingerprint engine, account identity, and egress without exposing secrets', async () => {
  const tempDir = await mkdtemp(path.join(os.tmpdir(), 'geopress-browser-composed-'));
  const profileDir = path.join(tempDir, 'profile');
  const executable = path.join(tempDir, 'chrome');
  const identitySecret = 'identity-secret-with-enough-bytes';
  const proxyPassword = 'proxy-secret';
  let egressHealthChecks = 0;
  let egressCloseCount = 0;
  const launches = [];

  try {
    await writeFile(executable, '#!/bin/sh\nexit 0\n');
    await chmod(executable, 0o755);
    const runtimePolicy = resolveBrowserRuntimePolicy({
      commandLine: {
        'workspace-id': 'wks_1',
        'account-id': 'acc_1',
        'browser-identity-revision': 'v2',
        'browser-identity-group': 'operator_1',
      },
      environment: {
        GEOPRESS_BROWSER_ENGINE: 'fingerprint_desktop_chromium',
        GEOPRESS_BROWSER_PERSONA: LINUX_HOME_BROWSER_PERSONA,
        GEOPRESS_FINGERPRINT_CHROMIUM_PATH: executable,
        GEOPRESS_BROWSER_IDENTITY_SECRET: identitySecret,
      },
      hostPlatform: 'linux',
      hostArchitecture: 'x64',
    });
    const managed = await launchPersistentBrowserContext({
      playwright: {
        chromium: {
          async launchPersistentContext(actualProfileDir, options) {
            launches.push({ actualProfileDir, options });
            return { async close() {} };
          },
        },
      },
      profileDir,
      purpose: 'publish',
      runtimePolicy,
      egressAdapters: [{
        id: 'datacenter_direct',
        async openSession({ identity, purpose }) {
          assert.equal(identity.identityRevision, 'v2');
          assert.equal(purpose, 'publish');
          return {
            contextOptions: { proxy: { server: 'http://proxy.test', password: proxyPassword } },
            descriptor: { mode: 'direct', region: 'cn-east', password: proxyPassword },
            async assertHealthy() { egressHealthChecks += 1; },
            async close() { egressCloseCount += 1; },
          };
        },
      }],
    });

    assert.equal(launches.length, 1);
    assert.equal(launches[0].options.executablePath, executable);
    assert.equal(launches[0].options.proxy.password, proxyPassword);
    assert.equal(launches[0].options.args.some((value) => value.startsWith('--fingerprint=')), true);
    assert.equal(launches[0].options.args.includes('--lang=zh-CN'), true);
    assert.equal(launches[0].options.args.includes('--timezone=Asia/Shanghai'), true);
    const descriptor = JSON.stringify(managed.descriptor);
    assert.equal(descriptor.includes(identitySecret), false);
    assert.equal(descriptor.includes(proxyPassword), false);
    assert.equal(descriptor.includes(executable), false);
    assert.equal(managed.descriptor.identityRevision, 'v2');
    assert.equal(managed.descriptor.identityGrouping, 'configured_group');
    assert.equal(managed.descriptor.fingerprintConfigured, true);
    assert.equal(managed.descriptor.proxyConfigured, true);
    await managed.assertEgressHealthy();
    await managed.close();
    await managed.close();
    assert.equal(egressHealthChecks, 2);
    assert.equal(egressCloseCount, 1);
  } finally {
    await rm(tempDir, { recursive: true, force: true });
  }
});

test('managed context releases its profile lease when browser launch fails', async () => {
  const tempDir = await mkdtemp(path.join(os.tmpdir(), 'geopress-browser-launch-failure-'));
  const profileDir = path.join(tempDir, 'profile');
  const executable = path.join(tempDir, 'chrome');
  const playwright = {
    chromium: {
      async launchPersistentContext() {
        throw new Error('launch failed');
      },
    },
  };

  try {
    await writeFile(executable, '#!/bin/sh\nexit 0\n');
    await chmod(executable, 0o755);
    const runtimePolicy = resolveBrowserRuntimePolicy({
      commandLine: { 'workspace-id': 'wks_1', 'account-id': 'acc_1' },
      environment: {
        GEOPRESS_FINGERPRINT_CHROMIUM_PATH: executable,
        GEOPRESS_BROWSER_IDENTITY_SECRET: 'identity-secret-with-enough-bytes',
      },
      hostPlatform: 'linux',
      hostArchitecture: 'x64',
    });
    await assert.rejects(
      launchPersistentBrowserContext({ playwright, profileDir, purpose: 'publish', runtimePolicy }),
      /launch failed/,
    );
    const next = await acquireBrowserProfileLease({ profileDir, purpose: 'login' });
    await next.release();
  } finally {
    await rm(tempDir, { recursive: true, force: true });
  }
});
