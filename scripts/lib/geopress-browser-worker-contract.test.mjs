import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

const libDir = path.dirname(fileURLToPath(import.meta.url));
const scriptsDir = path.resolve(libDir, '..');

const interactionWorkers = [
  'lib/geopress-browser-login.mjs',
  'lib/geopress-browser-publish.mjs',
  'xiaohongshu-browser-login.mjs',
  'xiaohongshu-browser-publish.mjs',
  'xiaohongshu-account-metadata.mjs',
  'xiaohongshu-content-metadata.mjs',
  'sohu-browser-phone-login.mjs',
  'sohu-account-metadata.mjs',
  'toutiao-account-metadata.mjs',
  'browser-platform-metadata-probe.mjs',
];

const sharedEntrypoints = Object.freeze({
  'netease-browser-login.mjs': 'runBrowserLogin',
  'toutiao-browser-login.mjs': 'runBrowserLogin',
  'netease-browser-publish.mjs': 'runBrowserPublish',
  'toutiao-browser-publish.mjs': 'runBrowserPublish',
  'sohu-browser-publish.mjs': 'runBrowserPublish',
});

test('all configured platform workers use the shared interaction architecture', async () => {
  for (const relativePath of interactionWorkers) {
    const source = await readFile(path.join(scriptsDir, relativePath), 'utf8');
    assert.match(source, /createBrowserInteraction/, `${relativePath} must create the shared interaction engine`);
  }
  for (const [relativePath, helper] of Object.entries(sharedEntrypoints)) {
    const source = await readFile(path.join(scriptsDir, relativePath), 'utf8');
    assert.match(source, new RegExp(`\\b${helper}\\b`), `${relativePath} must use ${helper}`);
  }
});

test('managed workers contain no direct locator click or keyboard press calls', async () => {
  for (const relativePath of interactionWorkers) {
    const source = await readFile(path.join(scriptsDir, relativePath), 'utf8');
    const directClickLines = source.split('\n').filter((line) => line.includes('.click(')
      && !line.includes('interaction.click(')
      && !line.includes('actionPolicy.click('));
    const directPressLines = source.split('\n').filter((line) => line.includes('keyboard.press('));
    assert.deepEqual(directClickLines, [], `${relativePath} contains direct click calls`);
    assert.deepEqual(directPressLines, [], `${relativePath} contains direct keyboard press calls`);
  }
});
