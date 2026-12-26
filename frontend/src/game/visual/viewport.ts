// Include trees rooted just outside the camera and a tile of rounding margin.
export function visibleChunks(x: number, y: number, width: number, height: number, chunkPx: number, tile: number) {
  const padding = 2 * tile;
  return {
    left: Math.floor((x - width / 2 - padding) / chunkPx),
    right: Math.floor((x + width / 2 + padding) / chunkPx),
    top: Math.floor((y - height / 2 - padding) / chunkPx),
    bottom: Math.floor((y + height / 2 + padding) / chunkPx),
  };
}
