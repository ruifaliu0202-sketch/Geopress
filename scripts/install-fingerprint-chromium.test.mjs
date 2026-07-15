import assert from 'node:assert/strict';
import { chmod, mkdtemp, mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import test from 'node:test';

import { sha256File } from './lib/geopress-browser-artifact.mjs';

test('installs a verified external browser archive and records provenance', async () => {
  const tempDir = await mkdtemp(path.join(os.tmpdir(), 'geopress-browser-installer-'));
  try {
    const payloadDir = path.join(tempDir, 'payload', 'browser');
    const archivePath = path.join(tempDir, 'browser.tar.xz');
    const installRoot = path.join(tempDir, 'installed');
    const manifestPath = path.join(tempDir, 'manifest.json');
    await mkdir(payloadDir, { recursive: true });
    const sourceExecutable = path.join(payloadDir, 'chrome');
    await writeFile(sourceExecutable, '#!/bin/sh\nexit 0\n', 'utf8');
    await chmod(sourceExecutable, 0o755);
    const archived = spawnSync('tar', ['-cJf', archivePath, '-C', path.join(tempDir, 'payload'), '.']);
    assert.equal(archived.status, 0, archived.stderr?.toString());
    const checksum = await sha256File(archivePath);
    const size = (await import('node:fs/promises')).stat(archivePath).then((item) => item.size);
    await writeFile(manifestPath, JSON.stringify({
      schemaVersion: 1,
      engine: 'fingerprint_desktop_chromium',
      platform: 'linux',
      architecture: 'x64',
      chromiumVersion: '148.0.7778.215-test',
      chromiumMajor: 148,
      playwrightCompatibility: 'test',
      upstream: {
        repository: 'https://example.test/source',
        sourceTag: 'test-tag',
        sourceCommit: '1111111111111111111111111111111111111111',
        license: 'BSD-3-Clause'
      },
      artifact: {
        name: 'browser.tar.xz',
        url: 'https://example.test/browser.tar.xz',
        size: await size,
        sha256: checksum
      },
      launchContract: {
        fingerprintFlag: '--fingerprint',
        platform: 'linux',
        brand: 'Chrome',
        brandVersion: '148.0.7778.215'
      }
    }), 'utf8');

    const installed = spawnSync(process.execPath, [
      path.resolve('scripts/install-fingerprint-chromium.mjs'),
      '--manifest', manifestPath,
      '--archive', archivePath,
      '--install-root', installRoot,
    ], { encoding: 'utf8' });
    assert.equal(installed.status, 0, installed.stderr);
    const record = JSON.parse(installed.stdout.trim());
    assert.equal(record.artifactSha256, checksum);
    assert.equal(record.engine, 'fingerprint_desktop_chromium');
    assert.equal(await readFile(record.executablePath, 'utf8'), '#!/bin/sh\nexit 0\n');
    const persisted = JSON.parse(await readFile(path.join(path.dirname(record.executablePath), '..', 'geopress-install.json'), 'utf8'));
    assert.equal(persisted.sourceCommit, '1111111111111111111111111111111111111111');
  } finally {
    await rm(tempDir, { recursive: true, force: true });
  }
});
