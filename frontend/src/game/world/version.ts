// Versions describe logical terrain, never artwork or animation.
export const GENERATOR_VERSION = 3;

export function supportsGenerator(version: unknown): boolean {
  return version === 1 || version === 2 || version === GENERATOR_VERSION;
}
