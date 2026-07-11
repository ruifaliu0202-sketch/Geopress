import assert from 'node:assert/strict';
import test from 'node:test';

import {
  DEFAULT_BROWSER_USER_AGENT,
  resolveBrowserUserAgent,
} from './geopress-browser-runtime.mjs';

test('uses the project default user agent', () => {
  assert.equal(resolveBrowserUserAgent({ environment: {} }), DEFAULT_BROWSER_USER_AGENT);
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
