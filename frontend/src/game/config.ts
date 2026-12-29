import type { Position } from './map/position';
import Phaser from 'phaser';
import type { Inventory } from './inventory/types';
import type { MapCell } from './map/types';
import { WorldScene } from './scenes/WorldScene';

export type PlaySession = {
  gameId: string;
  onMenu?: () => void;
  onGuide?: () => void;
  onPerson?: (person:import('./npc/snapshot').Human)=>void;
  onVitals?: (v:import('./ui/vitals').Vitals) => void;
  onProgress?: (percent: number) => void;
  worldSeed: number;
  generatorVersion: number;
  playerId: string;
  login: string;
  spawn: Position;
  cells: MapCell[];
  mapRevision?: number;
  onRefreshInventory: () => void;
  onOpenChest: (target: Position, nearby: Position[]) => void;
  onToggleInventory: () => void;
  onToggleCraft: (station?: Position) => void;
  onInventory: (inventory: Inventory) => void;
};

export const playSessionKey = 'playSession';

export function createGameConfig(
  parent: HTMLElement,
  session: PlaySession,
): Phaser.Types.Core.GameConfig {
  return {
    type: Phaser.AUTO,
    parent,
    backgroundColor: '#0b1020',
    pixelArt: true,
    scale: {
      mode: Phaser.Scale.RESIZE,
      width: parent.clientWidth || window.innerWidth,
      height: parent.clientHeight || window.innerHeight,
      autoCenter: Phaser.Scale.CENTER_BOTH,
    },
    scene: [WorldScene],
    banner: false,
    callbacks: {
      preBoot(game) {
        game.registry.set(playSessionKey, session);
      },
    },
  };
}
