import type Phaser from 'phaser';

/** Build once per Phaser game, at native pixel resolution. */
export function texture(
  scene: Phaser.Scene,
  key: string,
  width: number,
  height: number,
  paint: (ctx: CanvasRenderingContext2D) => void,
): void {
  if (scene.textures.exists(key)) return;
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d')!;
  ctx.imageSmoothingEnabled = false;
  paint(ctx);
  scene.textures.addCanvas(key, canvas);
}

export function pixels(
  ctx: CanvasRenderingContext2D,
  palette: Record<string, string>,
  rows: readonly string[],
  x = 0,
  y = 0,
): void {
  rows.forEach((row, dy) => {
    for (let dx = 0; dx < row.length; dx++) {
      const color = palette[row[dx]];
      if (!color) continue;
      ctx.fillStyle = color;
      ctx.fillRect(x + dx, y + dy, 1, 1);
    }
  });
}
