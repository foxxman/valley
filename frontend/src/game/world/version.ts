// Versions describe logical terrain, never artwork or animation.
export const GENERATOR_VERSION = 2;

export function supportsGenerator(version: unknown): boolean {
  return version === 1 || version === GENERATOR_VERSION;
}
