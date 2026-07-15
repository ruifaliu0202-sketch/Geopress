import assert from 'node:assert/strict';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import {
  loadBrowserArtifactManifest,
  sha256File,
  validateBrowserArtifactManifest,
  verifyBrowserArtifactArchive,
} from './geopress-browser-artifact.mjs';

const manifestPath = path.resolve('deploy/browser/fingerprint-chromium-linux-x64.json');

test('loads the pinned Linux fingerprint Chromium manifest', async () => {
  const manifest = await loadBrowserArtifactManifest(manifestPath);
  assert.equal(manifest.chromiumMajor, 148);
  assert.equal(manifest.upstream.sourceTag, manifest.chromiumVersion);
  assert.equal(manifest.launchContract.fingerprintFlag, '--fingerprint');
  assert.equal(Object.isFrozen(manifest.artifact), true);
});

test('validates source, release, and launch provenance', async () => {
  const manifest = await loadBrowserArtifactManifest(manifestPath);
  for (const invalid of [
    { ...manifest, engine: 'stock_chromium' },
    { ...manifest, upstream: { ...manifest.upstream, sourceCommit: 'short' } },
    { ...manifest, artifact: { ...manifest.artifact, sha256: 'bad' } },
    { ...manifest, artifact: { ...manifest.artifact, name: '../browser.tar.xz' } },
    { ...manifest, chromiumVersion: '../../outside' },
    { ...manifest, launchContract: { ...manifest.launchContract, fingerprintFlag: '--other' } },
  ]) {
    assert.throws(() => validateBrowserArtifactManifest(invalid));
  }
});

test('verifies archive bytes against the manifest checksum', async () => {
  const tempDir = await mkdtemp(path.join(os.tmpdir(), 'geopress-browser-artifact-'));
  try {
    const archivePath = path.join(tempDir, 'fixture.tar.xz');
    await writeFile(archivePath, 'artifact fixture');
    const checksum = await sha256File(archivePath);
    const pinned = await loadBrowserArtifactManifest(manifestPath);
    const fixtureManifest = {
      ...pinned,
      artifact: { ...pinned.artifact, size: 16, sha256: checksum },
    };
    const result = await verifyBrowserArtifactArchive(archivePath, fixtureManifest);
    assert.deepEqual(result, { name: pinned.artifact.name, sha256: checksum, verified: true });
    await assert.rejects(
      verifyBrowserArtifactArchive(archivePath, pinned),
      (error) => error?.code === 'browser_artifact_checksum_mismatch',
    );
  } finally {
    await rm(tempDir, { recursive: true, force: true });
  }
});
