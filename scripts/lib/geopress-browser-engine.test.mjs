import assert from 'node:assert/strict';
import { chmod, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import {
  FINGERPRINT_DESKTOP_CHROMIUM_ENGINE,
  resolveBrowserEngine,
} from './geopress-browser-engine.mjs';

test('rejects stock Chromium instead of falling back from the managed runtime', async () => {
  await assert.rejects(
    resolveBrowserEngine({ engineID: 'stock_chromium' }),
    (error) => error?.code === 'fingerprint_browser_required',
  );
});

test('materializes the pinned fingerprint desktop engine without exposing its seed', async () => {
  const tempDir = await mkdtemp(path.join(os.tmpdir(), 'geopress-fingerprint-engine-'));
  try {
    const executable = path.join(tempDir, 'chrome');
    await writeFile(executable, '#!/bin/sh\nexit 0\n');
    await chmod(executable, 0o755);
    const seed = 123456789;
    const engine = await resolveBrowserEngine({
      engineID: FINGERPRINT_DESKTOP_CHROMIUM_ENGINE,
      environment: { GEOPRESS_FINGERPRINT_CHROMIUM_PATH: executable },
      hostPlatform: 'linux',
      hostArchitecture: 'x64',
      persona: 'cn_home_linux_desktop',
      identity: { fingerprintSeed: seed },
      baseLaunchOptions: {
        headless: true,
        args: ['--disable-blink-features=AutomationControlled', '--no-sandbox'],
        viewport: { width: 1536, height: 864 },
      },
    });
    assert.equal(engine.launchOptions.headless, false);
    assert.equal(engine.launchOptions.executablePath, executable);
    assert.equal(engine.launchOptions.args.includes('--disable-blink-features=AutomationControlled'), false);
    assert.equal(engine.launchOptions.args.includes(`--fingerprint=${seed}`), true);
    assert.equal(engine.launchOptions.args.includes('--fingerprint-platform=linux'), true);
    const serialized = JSON.stringify(engine.descriptor);
    assert.equal(serialized.includes(String(seed)), false);
    assert.equal(serialized.includes(executable), false);
    assert.equal(engine.descriptor.browserBuild, '148.0.7778.215');
  } finally {
    await rm(tempDir, { recursive: true, force: true });
  }
});

test('discovers a checksum-bound installed executable when no path override is set', async () => {
  const tempDir = await mkdtemp(path.join(os.tmpdir(), 'geopress-fingerprint-install-'));
  const installDir = path.join(tempDir, 'fingerprint-chromium-148.0.7778.215-linux-x64');
  const executable = path.join(installDir, 'chrome');
  try {
    await mkdir(installDir, { recursive: true });
    await writeFile(executable, '#!/bin/sh\nexit 0\n');
    await chmod(executable, 0o755);
    await writeFile(path.join(installDir, 'geopress-install.json'), JSON.stringify({
      engine: FINGERPRINT_DESKTOP_CHROMIUM_ENGINE,
      chromiumVersion: '148.0.7778.215',
      sourceCommit: '3f61b0dfa665e883da8824b1450601fc529dd006',
      artifactSha256: '70d239830332e5820aa34dfcb284161cac0429eee25da642830afe04bda717f4',
      executablePath: executable,
    }));

    const engine = await resolveBrowserEngine({
      environment: { GEOPRESS_FINGERPRINT_CHROMIUM_INSTALL_ROOT: tempDir },
      hostPlatform: 'linux',
      hostArchitecture: 'x64',
      persona: 'cn_home_linux_desktop',
      identity: { fingerprintSeed: 42 },
    });
    assert.equal(engine.launchOptions.executablePath, executable);
    assert.equal(engine.descriptor.fingerprintConfigured, true);
  } finally {
    await rm(tempDir, { recursive: true, force: true });
  }
});

test('rejects unsupported hosts, missing identity, and user-agent conflicts', async () => {
  const common = {
    engineID: FINGERPRINT_DESKTOP_CHROMIUM_ENGINE,
    persona: 'cn_home_linux_desktop',
    identity: { fingerprintSeed: 42 },
  };
  await assert.rejects(
    resolveBrowserEngine({ ...common, hostPlatform: 'win32', hostArchitecture: 'x64' }),
    (error) => error?.code === 'fingerprint_browser_host_mismatch',
  );
  await assert.rejects(
    resolveBrowserEngine({ ...common, identity: {} }),
    (error) => error?.code === 'fingerprint_browser_identity_required',
  );
  await assert.rejects(
    resolveBrowserEngine({ ...common, baseLaunchOptions: { userAgent: 'override' } }),
    (error) => error?.code === 'fingerprint_browser_user_agent_conflict',
  );
});
