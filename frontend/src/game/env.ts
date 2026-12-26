function readNumber(value: string | undefined, fallback: number): number {
  if (value === undefined || value === '') {
    return fallback;
  }

  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : fallback;
}

export const gameEnv = {
  tileSize: 32,
  chunkSize: 16,
  playerSpeed: readNumber(import.meta.env.VITE_PLAYER_SPEED, 160),
} as const;
