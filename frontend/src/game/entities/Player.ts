import { pace } from '../ui/vitals';
import { railBlocks } from '../world/bridge';
import { overlapCenter } from '../map/position';
import Phaser from 'phaser';
import { gameEnv } from '../env';
import { AssetKey } from '../assets';
import { movementMode } from '../ui/pause';
import type { ChunkWorld } from '../world/chunkWorld';
import { SWIM_SPEED_FACTOR, swimStateAt } from './swim';
import { AvatarPose } from '../visual/avatar';

type PlayerOptions = {
  scene: Phaser.Scene;
  x: number;
  y: number;
  world: ChunkWorld;
  tileSize: number;
};

export class Player {
  readonly sprite: Phaser.GameObjects.Image;

  private readonly cursors: Phaser.Types.Input.Keyboard.CursorKeys;
  private readonly wasd: {
    up: Phaser.Input.Keyboard.Key;
    down: Phaser.Input.Keyboard.Key;
    left: Phaser.Input.Keyboard.Key;
    right: Phaser.Input.Keyboard.Key;
  };

  private readonly world: ChunkWorld;
  private readonly tileSize: number;
  private readonly speed: number;
  private readonly halfSize: number;
  private previousTile?: { x: number; y: number };
  readonly pose: AvatarPose;
  private facingAxis: { x: -1 | 0 | 1; y: -1 | 0 | 1 } = { x: 0, y: 1 };

  constructor({ scene, x, y, world, tileSize }: PlayerOptions) {
    this.world = world;
    this.tileSize = tileSize;
    this.speed = gameEnv.playerSpeed;
    this.halfSize = tileSize * 0.3;
    this.sprite = scene.add.image(x, y, AssetKey.Player);
    this.pose = new AvatarPose(this.sprite, tileSize);
    this.pose.update(swimStateAt(world, x, y, tileSize), this.facing);

    if (!scene.input.keyboard) {
      throw new Error('Keyboard input is required for player movement');
    }

    this.cursors = scene.input.keyboard.createCursorKeys();
    this.wasd = {
      up: scene.input.keyboard.addKey(Phaser.Input.Keyboard.KeyCodes.W),
      down: scene.input.keyboard.addKey(Phaser.Input.Keyboard.KeyCodes.S),
      left: scene.input.keyboard.addKey(Phaser.Input.Keyboard.KeyCodes.A),
      right: scene.input.keyboard.addKey(Phaser.Input.Keyboard.KeyCodes.D),
    };
  }

  /** Ровно одна ось ненулевая. До первого нажатия взгляд направлен вниз. */
  get facing(): { x: -1 | 0 | 1; y: -1 | 0 | 1 } {
    return this.facingAxis;
  }

  update(deltaMs: number): void {
    const mode = movementMode(this.sprite.scene.registry);
    const arrows = mode === 'normal' ? this.cursors : undefined;
    this.pose.rest = this.sprite.scene.registry.get('vitals')?.rest;
    const rest = this.pose.rest?.kind;
    if (mode !== 'paused' && !rest) this.trackFacing(arrows);
    const swim = swimStateAt(this.world, this.sprite.x, this.sprite.y, this.tileSize);
    if (mode !== 'paused' && !rest) this.move(deltaMs, swim.inWater, arrows);
    this.pose.update(swimStateAt(this.world, this.sprite.x, this.sprite.y, this.tileSize), this.facing);
  }

  private move(deltaMs: number, inWater: boolean, arrows?: Phaser.Types.Input.Keyboard.CursorKeys): void {
    const delta = deltaMs / 1000;
    let vx = 0;
    let vy = 0;

    if (arrows?.left?.isDown || this.wasd.left.isDown) {
      vx -= 1;
    }
    if (arrows?.right?.isDown || this.wasd.right.isDown) {
      vx += 1;
    }
    if (arrows?.up?.isDown || this.wasd.up.isDown) {
      vy -= 1;
    }
    if (arrows?.down?.isDown || this.wasd.down.isDown) {
      vy += 1;
    }

    if (vx === 0 && vy === 0) {
      return;
    }

    const moveSpeed = this.speed * pace(this.sprite.scene.registry.get('vitals'),inWater,!!arrows?.shift.isDown) * (inWater ? SWIM_SPEED_FACTOR : 1);
    const length = Math.hypot(vx, vy);
    vx = (vx / length) * moveSpeed * delta;
    vy = (vy / length) * moveSpeed * delta;

    const { x, y } = this.sprite;
    // A long frame must not skip a rail or a one-cell barrier.
    const steps = Math.ceil(Math.max(Math.abs(vx), Math.abs(vy)) / (this.tileSize / 5));
    for (let i = 0; i < steps; i++) {
      const nextX = this.sprite.x + vx / steps;
      const nextY = this.sprite.y + vy / steps;
      if (this.canOccupy(nextX, this.sprite.y)) this.sprite.x = nextX;
      if (this.canOccupy(this.sprite.x, nextY)) this.sprite.y = nextY;
    }
    if (Math.floor(x / this.tileSize) !== Math.floor(this.sprite.x / this.tileSize) ||
        Math.floor(y / this.tileSize) !== Math.floor(this.sprite.y / this.tileSize)) {
      this.previousTile = {x, y};
    }
  }

  private trackFacing(arrows?: Phaser.Types.Input.Keyboard.CursorKeys): void {
    const held: Array<{ key: Phaser.Input.Keyboard.Key | undefined; x: -1 | 0 | 1; y: -1 | 0 | 1 }> = [
      { key: this.wasd.left, x: -1, y: 0 },
      { key: arrows?.left, x: -1, y: 0 },
      { key: this.wasd.right, x: 1, y: 0 },
      { key: arrows?.right, x: 1, y: 0 },
      { key: this.wasd.up, x: 0, y: -1 },
      { key: arrows?.up, x: 0, y: -1 },
      { key: this.wasd.down, x: 0, y: 1 },
      { key: arrows?.down, x: 0, y: 1 },
    ];
    let latest = -1;
    let next = this.facingAxis;
    for (const direction of held) {
      const key = direction.key;
      if (!key?.isDown || key.timeDown < latest) {
        continue;
      }
      latest = key.timeDown;
      next = { x: direction.x, y: direction.y };
    }
    if (latest >= 0) {
      this.facingAxis = next;
    }
  }

  correctPosition(x: number, y: number): void {
    this.sprite.setPosition(x, y);
    this.previousTile = undefined;
    this.resolveOverlap();
  }

  resolveOverlap(): void {
    if (this.canOccupy(this.sprite.x, this.sprite.y)) return;
    const next = overlapCenter(this.sprite, this.previousTile, this.tileSize, (x, y) => this.world.isWalkableAt(x, y));
    this.previousTile = undefined;
    if (next) this.sprite.setPosition(next.x, next.y);
  }

  private canOccupy(x: number, y: number): boolean {
    const points = [
      { x: x - this.halfSize, y: y - this.halfSize },
      { x: x + this.halfSize, y: y - this.halfSize },
      { x: x - this.halfSize, y: y + this.halfSize },
      { x: x + this.halfSize, y: y + this.halfSize },
    ];

    const cx = Math.floor(this.sprite.x / this.tileSize);
    const cy = Math.floor(this.sprite.y / this.tileSize);
    const nx = Math.floor(x / this.tileSize), ny = Math.floor(y / this.tileSize);
    return points.every((point) => {
      const tileX = Math.floor(point.x / this.tileSize);
      const tileY = Math.floor(point.y / this.tileSize);
      return this.world.isWalkableAt(tileX, tileY) &&
        !railBlocks(this.world, cx, cy, tileX, tileY) && !railBlocks(this.world, nx, ny, tileX, tileY);
    });
  }
}
