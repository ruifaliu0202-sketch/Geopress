export const DEFAULT_BROWSER_USER_AGENT =
  'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.7827.102 Safari/537.36';

export function resolveBrowserUserAgent({
  commandLineUserAgent,
  platformUserAgent,
  environment = process.env,
} = {}) {
  const candidates = [
    commandLineUserAgent,
    platformUserAgent,
    environment.GEOPRESS_BROWSER_USER_AGENT,
    DEFAULT_BROWSER_USER_AGENT,
  ];

  for (const candidate of candidates) {
    if (typeof candidate === 'string' && candidate.trim()) {
      return candidate.trim();
    }
  }

  return DEFAULT_BROWSER_USER_AGENT;
}
