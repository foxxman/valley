// Versions describe logical terrain, never artwork or animation.
export const GENERATOR_VERSION = 1;

export function supportsGenerator(version: unknown): boolean {
  return version === GENERATOR_VERSION;
}
