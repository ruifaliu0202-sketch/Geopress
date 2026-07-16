import assert from 'node:assert/strict';
import test from 'node:test';

import {
  LINUX_HOME_BROWSER_PERSONA,
  materializeBrowserPersona,
  resolveBrowserPersonaPolicy,
} from './geopress-browser-persona.mjs';

test('keeps persona as a host policy and selects a stable identity cohort', () => {
  const policy = resolveBrowserPersonaPolicy({
    personaID: LINUX_HOME_BROWSER_PERSONA,
    hostPlatform: 'linux',
    hostArchitecture: 'x64',
  });
  const first = materializeBrowserPersona({ policy, fingerprintSeed: 123456789 });
  const repeated = materializeBrowserPersona({ policy, fingerprintSeed: 123456789 });
  const different = materializeBrowserPersona({ policy, fingerprintSeed: 123456790 });

  assert.deepEqual(first, repeated);
  assert.notEqual(first.cohort, different.cohort);
  assert.equal(first.descriptor.personaRole, 'host_policy');
  assert.equal(first.descriptor.surfaceCohortSource, 'browser_identity_group');
  assert.ok(first.launchOptions.viewport.width <= first.launchOptions.screen.width);
  assert.ok(first.launchOptions.viewport.height <= first.launchOptions.screen.height);
});

test('rejects personas on incompatible hosts and cohorts without an identity seed', () => {
  assert.throws(
    () => resolveBrowserPersonaPolicy({
      personaID: LINUX_HOME_BROWSER_PERSONA,
      hostPlatform: 'win32',
      hostArchitecture: 'x64',
    }),
    (error) => error?.code === 'browser_persona_host_mismatch',
  );
  const policy = resolveBrowserPersonaPolicy({
    personaID: LINUX_HOME_BROWSER_PERSONA,
    hostPlatform: 'linux',
    hostArchitecture: 'x64',
  });
  assert.throws(
    () => materializeBrowserPersona({ policy }),
    (error) => error?.code === 'browser_persona_identity_required',
  );
});
