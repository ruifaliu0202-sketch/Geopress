#!/usr/bin/env node

import { createWriteStream } from 'node:fs';
import { chmod, mkdir, mkdtemp, readdir, rename, rm, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { pipeline } from 'node:stream/promises';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';

import {
  loadBrowserArtifactManifest,
  verifyBrowserArtifactArchive,
} from './lib/geopress-browser-artifact.mjs';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const projectRoot = path.resolve(scriptDir, '..');
const args = parseArgs(process.argv.slice(2));
const manifestPath = path.resolve(args.manifest || path.join(projectRoot, 'deploy', 'browser', 'fingerprint-chromium-linux-x64.json'));
const installRoot = path.resolve(args['install-root'] || process.env.GEOPRESS_FINGERPRINT_CHROMIUM_INSTALL_ROOT || path.join(projectRoot, 'runtime', 'browser-engines'));

const manifest = await loadBrowserArtifactManifest(manifestPath);
const targetDir = path.join(installRoot, `fingerprint-chromium-${manifest.chromiumVersion}-linux-x64`);
await mkdir(installRoot, { recursive: true });
const tempDir = await mkdtemp(path.join(installRoot, '.fingerprint-chromium-install-'));
try {
  const archivePath = path.join(tempDir, manifest.artifact.name);
  if (args.archive) {
    await copyFileStream(path.resolve(args.archive), archivePath);
  } else {
    await download(manifest.artifact.url, archivePath);
  }
  await verifyBrowserArtifactArchive(archivePath, manifest);

  const extractedDir = path.join(tempDir, 'extracted');
  await mkdir(extractedDir, { recursive: true });
  const extracted = spawnSync('tar', ['-xJf', archivePath, '-C', extractedDir], { stdio: 'inherit' });
  if (extracted.status !== 0) throw new Error(`tar extraction failed with status ${extracted.status}`);
  const executablePath = await findFile(extractedDir, 'chrome');
  if (!executablePath) throw new Error('fingerprint Chromium archive does not contain a chrome executable');
  await chmod(executablePath, 0o755);

  await rm(targetDir, { recursive: true, force: true });
  await rename(extractedDir, targetDir);
  const relativeExecutable = path.relative(extractedDir, executablePath);
  const installedExecutable = path.join(targetDir, relativeExecutable);
  const installRecord = {
    schemaVersion: 1,
    engine: manifest.engine,
    chromiumVersion: manifest.chromiumVersion,
    sourceTag: manifest.upstream.sourceTag,
    sourceCommit: manifest.upstream.sourceCommit,
    artifactSha256: manifest.artifact.sha256,
    executablePath: installedExecutable,
    installedAt: new Date().toISOString(),
  };
  await writeFile(path.join(targetDir, 'geopress-install.json'), JSON.stringify(installRecord, null, 2), 'utf8');
  process.stdout.write(`${JSON.stringify(installRecord)}\n`);
} finally {
  await rm(tempDir, { recursive: true, force: true });
}

async function download(url, destination) {
  const response = await fetch(url, { redirect: 'follow' });
  if (!response.ok || !response.body) throw new Error(`browser artifact download failed with HTTP ${response.status}`);
  await pipeline(response.body, createWriteStream(destination, { mode: 0o600 }));
}

async function copyFileStream(source, destination) {
  const { createReadStream } = await import('node:fs');
  await pipeline(createReadStream(source), createWriteStream(destination, { mode: 0o600 }));
}

async function findFile(directory, name) {
  const entries = await readdir(directory, { withFileTypes: true });
  for (const entry of entries) {
    const candidate = path.join(directory, entry.name);
    if (entry.isFile() && entry.name === name) return candidate;
    if (entry.isDirectory()) {
      const nested = await findFile(candidate, name);
      if (nested) return nested;
    }
  }
  return '';
}

function parseArgs(argv) {
  const result = {};
  for (let index = 0; index < argv.length; index += 1) {
    const part = argv[index];
    if (!part.startsWith('--')) continue;
    const key = part.slice(2);
    const value = argv[index + 1];
    if (value && !value.startsWith('--')) {
      result[key] = value;
      index += 1;
    } else {
      result[key] = true;
    }
  }
  return result;
}
