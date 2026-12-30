import type Phaser from 'phaser';
import { AssetKey } from '../assets';
import { swimStateAt } from '../entities/swim';
import { AvatarPose } from '../visual/avatar';
import type { ChunkWorld } from '../world/chunkWorld';
import type { MinimapMarker } from '../ui/Minimap';
import type { RoofLayer } from '../roof/RoofLayer';
import { actorDepth } from '../visual/depth';
import { SHADOW } from '../visual/trees';
import { rabbitFrame, rabbitPose } from './rabbit';
import type { Npc, Point } from './snapshot';

const SAMPLE_MS = 100;
const facing = {
  left: { x: -1, y: 0 },
  right: { x: 1, y: 0 },
  up: { x: 0, y: -1 },
  down: { x: 0, y: 1 },
};

class NpcView {
  private readonly sprite: Phaser.GameObjects.Image;
  private readonly rabbitShadow?: Phaser.GameObjects.Image;
  private label?: Phaser.GameObjects.Text;
  private readonly avatar?: AvatarPose;
  private remaining = 0;
  private distance = 0;
  x: number;
  y: number;

  constructor(
    private readonly scene: Phaser.Scene,
    public npc: Npc,
    private readonly tile: number,
  ) {
    this.x = npc.x;
    this.y = npc.y;
    if (npc.kind === 'human') {
      this.sprite = scene.add.image(npc.x, npc.y, AssetKey.Player).setVisible(false);
      this.avatar = new AvatarPose(this.sprite, tile);
      return;
    }
    this.sprite = scene.add
      .image(npc.x, npc.y, rabbitFrame(scene, npc.facing, 'sit'))
      .setDisplaySize(tile, tile)
      .setOrigin(0.5, 1)
      .setVisible(false);
    this.rabbitShadow = scene.add
      .image(npc.x, npc.y, SHADOW)
      .setDisplaySize(tile * 0.625, tile * 0.1875)
      .setAlpha(0.35)
      .setDepth(2)
      .setVisible(false);
  }

  receive(npc: Npc) {
    const moved = npc.x !== this.npc.x || npc.y !== this.npc.y;
    this.npc = npc;
    if (!moved) return;
    this.remaining = SAMPLE_MS;
    if (Math.hypot(npc.x - this.x, npc.y - this.y) > 2 * this.tile) {
      this.x = npc.x;
      this.y = npc.y;
      this.remaining = this.distance = 0;
    }
  }

  update(time: number, delta: number, roofs: RoofLayer | null, world: ChunkWorld,talking=false) {
    const { npc, sprite, tile } = this;
    // Finish at the last server position, never extrapolate past a missing packet.
    const moving = this.remaining > 0;
    if (moving) {
      const dt = Math.min(this.remaining, delta);
      const dx = ((npc.x - this.x) * dt) / this.remaining;
      const dy = ((npc.y - this.y) * dt) / this.remaining;
      this.x += dx;
      this.y += dy;
      this.distance += Math.hypot(dx, dy);
      this.remaining -= dt;
    } else if (npc.state !== 'wander' && npc.state !== 'return' && npc.state !== 'flee') {
      this.distance = 0;
    }
    const visible = !roofs?.hiddenAt(Math.floor(this.x / tile), Math.floor(this.y / tile));
    sprite.setVisible(visible);
    if (npc.kind === 'human') {
      sprite.setPosition(this.x, this.y);
      const p = npc.person;
      if (p && this.avatar) {
        this.avatar.mainHand = p.hand;
        this.avatar.rest = p.rest ? { kind: p.rest, x: p.x, y: p.y } : undefined;
        sprite.setTint([0xffffff, 0xffcabc, 0xe9e4ff, 0xffedab, 0xc8efdb, 0xc6dbff][p.color % 6]!);
        this.label ??= this.scene.add
          .text(0, 0, '', {
            fontFamily: '"Pixelify Sans",monospace',
            fontSize: '12px',
            color: '#fff3cf',
            backgroundColor: '#221923cc',
            padding: { x: 3, y: 1 },
          })
          .setDepth(10)
          .setOrigin(0.5, 1);
        const seat = p.rest && !['sit', 'sleep', 'campfire'].includes(p.rest);
        const caption =
          (talking?'💬 ':'')+p.name + (p.rest ? ' · ' + p.task : p.food < 25 ? ' · Голод' : p.fatigue >= 75 ? ' · Устал' : '');
        if (this.label.text !== caption) this.label.setText(caption);
        this.label
          .setVisible(visible)
          .setPosition(seat ? (p.x + 0.5) * tile : this.x, seat ? (p.y - 0.1) * tile : this.y - tile * 0.6);
      }
      // Use the interpolated tile so the waterline moves in sync with the feet.
      this.avatar?.update(swimStateAt(world, this.x, this.y, tile), facing[npc.facing]);
      return visible;
    }
    this.rabbitShadow?.setVisible(visible);
    if (!visible) return false;
    const { pose, lift } = rabbitPose(npc.state, moving ? this.distance : 0, tile, time);
    const key = rabbitFrame(this.scene, npc.facing, pose);
    if (sprite.texture.key !== key) sprite.setTexture(key);
    const foot = this.y + tile / 4;
    sprite.setPosition(this.x, foot - lift).setFlipX(npc.facing === 'left');
    const depth = actorDepth(foot);
    if (sprite.depth !== depth) sprite.setDepth(depth);
    this.rabbitShadow?.setPosition(this.x, foot - tile / 16);
    return true;
  }

  destroy() {
    this.label?.destroy();
    this.sprite.destroy();
    this.rabbitShadow?.destroy();
  }
}

export class NpcManager {
  talking = new Set<string>();
  human(id:string){
    const npc=this.views.get(id)?.npc;
    return npc?.kind==='human'&&npc.person?npc:undefined;
  }
  private readonly views = new Map<string, NpcView>();
  private debug?: { line: Phaser.GameObjects.Graphics; label: Phaser.GameObjects.Text };

  constructor(
    private readonly scene: Phaser.Scene,
    private readonly tile: number,
    private readonly world: ChunkWorld,
  ) {}

  replace(npcs: Npc[]) {
    const present = new Set(npcs.map((npc) => npc.id));
    for (const [id, view] of this.views) {
      if (present.has(id)) continue;
      view.destroy();
      this.views.delete(id);
    }
    for (const npc of npcs) {
      const current = this.views.get(npc.id);
      if (current?.npc.kind === npc.kind) current.receive(npc);
      else {
        current?.destroy();
        this.views.set(npc.id, new NpcView(this.scene, npc, this.tile));
      }
    }
  }

  update(time: number, delta: number, roofs: RoofLayer | null, player: Point) {
    let nearest: NpcView | undefined;
    let distance = Infinity;
    for (const view of this.views.values()) {
      if (
        !view.update(time, delta, roofs, this.world,this.talking.has(view.npc.id)) ||
        !this.debug ||
        !this.scene.cameras.main.worldView.contains(view.x, view.y)
      )
        continue;
      const d = Math.hypot(view.x - player.x, view.y - player.y);
      if (d < distance) {
        nearest = view;
        distance = d;
      }
    }
    if (!this.debug) return;
    const { line, label } = this.debug;
    line.clear();
    label.setVisible(!!nearest);
    if (!nearest) return;
    const { npc, x, y } = nearest;
    const text = npc.id + ' · ' + npc.state + ' · ' + (distance / this.tile).toFixed(1) + ' кл.';
    if (label.text !== text) label.setText(text);
    label.setPosition(x, y - this.tile);
    line.lineStyle(2, 0xffdc7c).strokeCircle(x, y, this.tile / 2);
    if (npc.target) {
      line.lineBetween(x, y, npc.target.x, npc.target.y);
      line.strokeCircle(npc.target.x, npc.target.y, 4);
    }
  }

  nearby(x: number, y: number, roofs: RoofLayer | null) {
    let nearest: Extract<Npc, { kind: 'human' }> | undefined;
    let best = 2.01;
    for (const { npc } of this.views.values()) {
      if (npc.kind !== 'human' || !npc.person) continue;
      const tx = Math.floor(npc.x / this.tile),
        ty = Math.floor(npc.y / this.tile);
      const d = Math.hypot(tx - x, ty - y);
      if (d < best && !roofs?.hiddenAt(tx, ty)) {
        nearest = npc;
        best = d;
      }
    }
    return nearest;
  }

  humanMarkers(): MinimapMarker[] {
    const markers: MinimapMarker[] = [];
    for (const view of this.views.values()) {
      if (view.npc.kind !== 'human') continue;
      markers.push({
        tileX: Math.floor(view.x / this.tile),
        tileY: Math.floor(view.y / this.tile),
        color: 0x000000,
      });
    }
    return markers;
  }

  toggleDebug() {
    if (this.debug) {
      this.debug.label.destroy();
      this.debug.line.destroy();
      this.debug = undefined;
      return;
    }
    this.debug = {
      line: this.scene.add.graphics().setDepth(9),
      label: this.scene.add
        .text(0, 0, '', {
          fontFamily: 'monospace',
          fontSize: '12px',
          color: '#ffdc7c',
          backgroundColor: '#191014cc',
          padding: { x: 5, y: 3 },
        })
        .setOrigin(0.5, 1)
        .setDepth(11),
    };
  }

  destroy() {
    if (this.debug) this.toggleDebug();
    this.replace([]);
  }
}
