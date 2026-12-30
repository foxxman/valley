import Phaser from 'phaser';
import { AssetKey } from '../assets';
import type { ChunkWorld } from '../world/chunkWorld';
import { AvatarPose } from '../visual/avatar';
import { swimStateAt } from './swim';

const APPROACH_MS = 80;
const SNAP_DISTANCE_TILES = 4;

type RemoteAvatarOptions = {
  scene: Phaser.Scene;
  x: number;
  y: number;
  login: string;
  tileSize: number;
  world: ChunkWorld;
};

/** Чужой игрок: тот же спрайт, что у своего, и логин мелким шрифтом. */
export class RemoteAvatar {
  readonly sprite: Phaser.GameObjects.Image;

  private readonly label: Phaser.GameObjects.Text;
  private readonly tileSize: number;
  private readonly world: ChunkWorld;
  readonly pose: AvatarPose;
  private readonly login:string;
  private targetX: number;
  private targetY: number;

  constructor({ scene, x, y, login, tileSize, world }: RemoteAvatarOptions) {
    this.login=login;
    this.tileSize = tileSize;
    this.world = world;
    this.targetX = x;
    this.targetY = y;
    this.sprite = scene.add.image(x, y, AssetKey.Player);
    this.pose = new AvatarPose(this.sprite, tileSize);
    this.pose.update(swimStateAt(world, x, y, tileSize));
    this.label = scene.add
      .text(x, y - this.tileSize * 0.6, login, {
        fontFamily: 'monospace',
        fontSize: '11px',
        color: '#ffffff',
        backgroundColor: '#00000088',
        padding: { x: 3, y: 1 },
      })
      .setOrigin(0.5, 1)
      .setDepth(11);
  }

  moveTo(x: number, y: number): void {
    this.targetX = x;
    this.targetY = y;
  }

  update(deltaMs: number,talking=false): void {
    const name=talking?'💬 '+this.login:this.login;
    if(this.label.text!==name)this.label.setText(name);
    const distance = Math.hypot(this.targetX - this.sprite.x, this.targetY - this.sprite.y);
    if (distance > this.tileSize * SNAP_DISTANCE_TILES) {
      this.sprite.setPosition(this.targetX, this.targetY);
    } else if (distance > 0.05) {
      const dx = this.targetX - this.sprite.x;
      const dy = this.targetY - this.sprite.y;
      const step = Math.min(1, deltaMs / APPROACH_MS);
      this.sprite.x += dx * step;
      this.sprite.y += dy * step;
    }
    this.pose.update(swimStateAt(this.world, this.sprite.x, this.sprite.y, this.tileSize));
    const r = this.pose.rest;
    if (r && !['sit','sleep','campfire'].includes(r.kind)) {
      this.label.setPosition((r.x+.5)*this.tileSize, (r.y-.1)*this.tileSize);
    } else this.label.setPosition(this.sprite.x, this.sprite.y - this.tileSize * 0.6);
  }

  setVisible(visible: boolean): void {
    this.sprite.setVisible(visible);
    this.label.setVisible(visible);
  }

  destroy(): void {
    this.sprite.destroy();
    this.label.destroy();
  }
}
