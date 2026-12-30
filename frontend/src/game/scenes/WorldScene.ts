import { layoutNames, type Nameplate } from '../visual/nameplates';
import type { WireCommand } from '../trade/types';
import { yardAction, yardFrames, yardFrame, yardStatus } from '../world/yard';
import { farmActions, farmTarget } from '../world/farm';
import { Atmosphere } from '../visual/Atmosphere';
import { NpcManager } from '../npc/NpcManager';
import { confirmActionPosition } from '../net/actionPosition';
import { RoofRemoval } from '../roof/removal';
import { RoofLayer } from '../roof/RoofLayer';
import { planRoof } from '../roof/plan';
import { roofFrames } from '../roof/tiles';
import { actorDepth } from '../visual/depth';
import { bridgeFrame, bridgeFrames, bridgeMask, isDeck } from '../world/bridge';
import { isFurnishing, restSpot, blocksMovement, buildingFrame, isWall, isDoor, wallMask } from '../world/features';
import { nearbyChests, interactionMapChanged, storageOpen, storageChanged, chestID } from '../storage/rules';
import type { PlacementBridge } from '../placement/Placement';
import { placementBridge, placementChanged, placementCells, placementKey } from '../placement/rules';
import { visibleChunks } from '../visual/viewport';
import Phaser from 'phaser';
import { ASSET_URLS, AssetKey, buildingTextures, buildingUrl } from '../assets';
import { playSessionKey, type PlaySession } from '../config';
import { worldKeys } from '../ui/worldKeys';
import { isPlayPaused, menuOpen } from '../ui/pause';
import { JournalWindow } from '../map/window';
import { gatherFlower, lootRubble, removeRoof, strikeTree, loadMap, toggleDoor } from '../map/api';
import type { MapCell } from '../map/types';
import { gameEnv } from '../env';
import { Player } from '../entities/Player';
import { RemoteAvatar } from '../entities/RemoteAvatar';
import { openGameChannel, type GameChannel, type RemotePlayer } from '../net/channel';
import { Minimap, minimapChunkRadius, type MinimapMarker } from '../ui/Minimap';
import { ChunkWorld } from '../world/chunkWorld';
import { wildBerries, FLORA_ASSET } from '../world/flora';
import { actionTarget, dismantleTarget, ActionKind, type ActionTarget } from '../world/gatherTarget';
import { resolveTerrainVisual } from '../world/terrainVisual';
import { GLINT, grassKey, INNER_TIP, registerGround, ROCK_VARIANTS, rockKey, shardKey } from '../visual/ground';
import { grassTone, variation, VARIANTS } from '../visual/variation';
import { registerTrees, TreeLayer } from '../visual/trees';
import { TileType } from '../world/tiles';

type ChunkVisuals = Phaser.GameObjects.GameObject[];

/**
 * Extra ring past the minimap and the draw window.
 * Shore autotile reads one tile outside a chunk; without this ring those
 * neighbors would be generated and dropped on every step.
 */
const DATA_KEEP_PADDING_CHUNKS = 1;
const POSITION_INTERVAL_MS = 50;
const visualLayers: Record<string, true> = {
  batch: true,
  feature: true,
  floor: true,
  rubble: true,
  terrain: true,
  tree: true,
  flora: true,
};
const barFill: Array<{ min: number; color: number }> = [
  { min: 0.5, color: 0x6fbf73 },
  { min: 0.25, color: 0xe0b84d },
  { min: 0, color: 0xd15b4c },
];

export class WorldScene extends Phaser.Scene {
  private atmosphere?: Atmosphere;
  private npcs?: NpcManager;
  private shortcuts?: ReturnType<typeof worldKeys>;
  private npcDebugKey?: Phaser.Input.Keyboard.Key;
  private journal?: JournalWindow;
  private player: Player | null = null;
  private world: ChunkWorld | null = null;
  private minimap: Minimap | null = null;
  private channel: GameChannel | null = null;
  private readonly remotes = new Map<string, RemoteAvatar>();
  private readonly treeLayer = new TreeLayer();
  private readonly chunkVisuals = new Map<string, ChunkVisuals>();
  private talking = new Set<string>();
  private latestRemotes: RemotePlayer[] = [];
  private selfColor: number | null = null;
  private remotesDirty = false;
  private tileSize = 32;
  private lastSentX = Number.NaN;
  private lastSentY = Number.NaN;
  private lastSentAt = Number.NEGATIVE_INFINITY;
  private positionDue = false;
  private readonly uprooting = new RoofRemoval();
  private uprootDown = false;
  private roofKey?: Phaser.Input.Keyboard.Key;
  private readonly removal = new RoofRemoval();
  private dismantleHint: Phaser.GameObjects.Text | null = null;
  private highlight: Phaser.GameObjects.Graphics | null = null;
  private durabilityBars: Phaser.GameObjects.Graphics | null = null;
  private roofs: RoofLayer | null = null;
  private notice?: Phaser.GameObjects.Text;
  private gatherBusy = false;
  private threshing?: {start:number; x:number; y:number; request:AbortController};
  private readonly drying = new Map<Phaser.GameObjects.Image, {due:number; key:string}>();
  private nextDryCheck = 0;
  private alive = true;

  constructor() {
    super('WorldScene');
  }

  preload(): void {
    const session = this.game.registry.get(playSessionKey) as PlaySession;
    this.load.on('progress', (value: number) => session.onProgress?.(65 + Math.floor(value * 30)));
    for (const key of [...buildingTextures, ...bridgeFrames, ...roofFrames]) this.load.image(key, buildingUrl(key));
    for (const frame of yardFrames) this.load.image(frame, '/assets/items/'+frame+'.png');
    for (const [key, url] of Object.entries(ASSET_URLS)) {
      this.load.image(key, url);
    }
  }

  create(): void {
    const session = this.game.registry.get(playSessionKey) as PlaySession | undefined;
    if (!session) {
      throw new Error('Play session is missing');
    }
    const { tileSize, chunkSize } = gameEnv;
    this.tileSize = tileSize;
    registerGround(this);
    registerTrees(this);
    this.world = new ChunkWorld(session.worldSeed, chunkSize, session.generatorVersion);
    this.world.loadCells(session.cells);
    this.roofs = new RoofLayer(this, this.world, tileSize);

    const { x: spawnX, y: spawnY } = session.spawn;
    this.journal = new JournalWindow(session.spawn, center => loadMap(session.gameId, center), (center, cells) => {
      if (!this.alive || !this.world) return;
      for (const { cx, cy } of this.world.replaceWindow(center, cells)) this.redrawChunk(cx, cy);
      this.roofs?.invalidate();
      this.player?.resolveOverlap();
      this.paintDurability();
      this.game.events.emit(placementChanged);
      this.game.events.emit(interactionMapChanged, this.world);
    }, session.mapRevision);
    this.lastSentX = spawnX;
    this.lastSentY = spawnY;

    this.drawViewport(spawnX, spawnY);

    this.player = new Player({
      scene: this,
      x: spawnX,
      y: spawnY,
      world: this.world,
      tileSize,
    });

    this.player.resolveOverlap();
    const player = this.player.sprite;
    const world = this.world;
    const bridge: PlacementBridge = {
      refresh: () => {
        this.journal?.reconnect();
        session.onRefreshInventory();
      },
      syncPosition: () => this.channel?.syncPosition(player.x, player.y) ?? Promise.resolve(false),
      read: kind => {
        const cells = placementCells(world, player, this.latestRemotes, tileSize, kind);
        if (kind === 'torch') for (const cell of cells) {
          const front = cell.y + Number(!!world.featureAt(cell.x, cell.y));
          if (this.roofs?.hiddenAt(cell.x, cell.y) || this.roofs?.hiddenAt(cell.x, front)) cell.free = false;
        }
        const camera = this.cameras.main;
        return { cells, size: tileSize, left: cells[0].x * tileSize - Math.round(camera.scrollX),
          top: cells[0].y * tileSize - Math.round(camera.scrollY) };
      },
      plan: (x, y) => planRoof(world, x, y),
      mask: (x, y) => wallMask(world.featureAt.bind(world), x, y),
      apply: result => {
        session.onInventory(result);
        this.applyMapCells(result.cell, result.cells);
        if (result.cell.layers.roof) this.showNotice('Крыша установлена · ' + (1 + (result.cells?.length ?? 0)) + ' шт. черепицы');
      },
    };
    this.game.registry.set(placementBridge, bridge);
    // Camera scroll is finalized after update. Refresh the overlay only when
    // the player moves, including the last frame before stopping.
    let lastX = player.x;
    let lastY = player.y;
    const followPlacement = () => {
      if (player.x === lastX && player.y === lastY) return;
      lastX = player.x;
      lastY = player.y;
      if (this.game.registry.get(placementKey)) this.game.events.emit(placementChanged);
    };
    this.events.on(Phaser.Scenes.Events.RENDER, followPlacement);
    this.atmosphere = new Atmosphere(this, world, tileSize);
    this.npcs = new NpcManager(this, tileSize, world);
    this.channel = openGameChannel({
      onTalking: ids=>{
        this.talking=new Set(ids);
        if(this.npcs)this.npcs.talking=this.talking;
      },
      onTrade: reply=>{
        if('closed' in reply){
          if(this.registry.get('personOpen'))session.onRefreshInventory();
          this.registry.set('personOpen',false);
          session.onPerson?.();
          if(reply.message)this.showNotice(reply.message);
          return;
        }
        if(!this.registry.get('personOpen')&&isPlayPaused(this.registry)){
          this.channel?.housing('trade',reply.peer,0,0,{action:'cancel',id:reply.id,revision:reply.revision});
          return;
        }
        this.registry.set('personOpen',true);
        session.onPerson?.({...reply,npc:this.npcs?.human(reply.peer)});
      },
      onHousing: msg=>this.showNotice(msg),
      onVitals: v => {
        if (!this.alive) return;
        this.registry.set('vitals',v);
        session.onVitals?.(v);
        if (v.error) this.showNotice(v.error,true);
      },
      onSky: (tick, sky) => this.atmosphere?.sync(tick, sky),
      onNpcs: npcs => this.npcs?.replace(npcs),
      gameId: session.gameId,
      selfId: session.playerId,
      x: player.x,
      y: player.y,
      onStrike: (id, hand, facing) => {
        this.syncRemotes();
        this.remotes.get(id)?.pose.strike(facing, hand);
      },
      onCorrection: (x, y) => this.player?.correctPosition(x, y),
      onSubscribed: () => {
        session.onRefreshInventory();
        this.journal?.reconnect();
        this.game.events.emit(storageChanged);
      },
      onChest: (x, y) => this.game.events.emit(storageChanged, chestID({x, y})),
      onPresence: ({ selfColor, players }) => {
        this.selfColor = selfColor;
        this.latestRemotes = players;
        this.remotesDirty = true;
        this.game.events.emit(placementChanged);
      },
      onMapInvalid: () => this.journal?.reconnect(),
      onMap: (cell, cells) => this.applyMapCells(cell, cells),
    });
    const shortcuts = this.shortcuts = worldKeys(this.game.registry, session);
    const wakeOnMove = (event: KeyboardEvent) => {
      if (this.registry.get('vitals')?.rest.kind && !isTextEntry(document.activeElement)) {
        shortcuts.wakeOnMove(event);
      }
    };
    const tradeCommand=(id:string,c:WireCommand)=>this.channel?.housing(c.action==='invite'?'invite':'trade',id,0,0,c);
    this.game.events.on('tradeCommand',tradeCommand);
    window.addEventListener('keydown', wakeOnMove, true);
    const onKey = (event: KeyboardEvent) => {
      if (!isTextEntry(document.activeElement)) {
        if (event.code === 'KeyX' && !event.repeat && !event.ctrlKey && !event.altKey && !event.metaKey &&
            !event.defaultPrevented && !isPlayPaused(this.registry)) this.uprootDown = true;
        shortcuts.keydown(event);
      }
    };
    const release = () => { this.uprootDown = false; };
    const keyUp = (e: KeyboardEvent) => { if (e.code === 'KeyX') release(); };
    window.addEventListener('keyup', keyUp);
    window.addEventListener('blur', release);
    window.addEventListener('keydown', onKey);
    const cleanup = () => {
      this.threshing?.request.abort();
      this.drying.clear();
      this.game.events.off('tradeCommand',tradeCommand);
      window.removeEventListener('keydown', wakeOnMove, true);
      window.removeEventListener('keyup', keyUp);
      window.removeEventListener('blur', release);
      window.removeEventListener('keydown', onKey);
      this.events.off(Phaser.Scenes.Events.RENDER, followPlacement);
      if (!this.alive) return;
      this.roofs?.destroy();
      this.roofs = null;
      this.journal?.close();
      this.alive = false;
      this.channel?.close();
      this.channel = null;
      this.atmosphere?.destroy();
      this.atmosphere = undefined;
      this.npcs?.destroy();
      this.npcs = undefined;
      for (const avatar of this.remotes.values()) {
        avatar.destroy();
      }
      this.remotes.clear();
    };
    this.events.once(Phaser.Scenes.Events.SHUTDOWN, cleanup);
    this.events.once(Phaser.Scenes.Events.DESTROY, cleanup);

    // No setBounds — infinite world; player locked to screen center.
    this.cameras.main.startFollow(this.player.sprite, true, 1, 1);
    this.cameras.main.setRoundPixels(true);
    this.cameras.main.setBackgroundColor(0x0b1020);

    const keyboard = this.input.keyboard;
    if (!keyboard) {
      throw new Error('Keyboard input is required for the inventory');
    }
    // createCursorKeys captures Space on both keydown and keyup, preventing native button clicks.
    keyboard.removeCapture(Phaser.Input.Keyboard.KeyCodes.SPACE);
    this.npcDebugKey = keyboard.addKey(Phaser.Input.Keyboard.KeyCodes.F3);
    this.roofKey = keyboard.addKey(Phaser.Input.Keyboard.KeyCodes.R);
    this.highlight = this.add.graphics().setDepth(19);
    this.durabilityBars = this.add.graphics().setDepth(12);
    this.paintDurability();

    const resizeHelp = () => {
      this.dismantleHint?.setWordWrapWidth(Math.max(135,this.scale.width-210));
    };
    this.scale.on('resize', resizeHelp);
    this.dismantleHint = this.add.text(12, 12, '', {
      fontFamily: '"Pixelify Sans", monospace', fontSize: '16px', color: '#ffe08a',
      backgroundColor: '#00000088', padding: {x: 8, y: 5},
    }).setScrollFactor(0).setDepth(100);
    this.dismantleHint.once('destroy', () => this.scale.off('resize', resizeHelp));
    resizeHelp();
    this.minimap = new Minimap({ scene: this });
    this.events.once(Phaser.Scenes.Events.RENDER, () => session.onProgress?.(100));
  }

  update(time: number, delta: number): void {
    if (this.npcDebugKey && Phaser.Input.Keyboard.JustDown(this.npcDebugKey) &&
        !this.game.registry.get(menuOpen) && !this.game.registry.get(storageOpen) &&
        !this.game.registry.get(placementKey) && !isTextEntry(document.activeElement)) this.npcs?.toggleDebug();
    if (this.player) this.player.pose.mainHand = this.game.registry.get('mainHand') ?? '';
    this.player?.update(delta);
    this.publishPosition(time);
    if (this.player) this.roofs?.update(this.player.sprite.x, this.player.sprite.y);
    this.syncRemotes();
    const plates: Nameplate[] = [];
    for (const [id, avatar] of this.remotes) {
      avatar.update(delta, this.talking.has(id));
      avatar.setVisible(!this.roofs?.hiddenAt(Math.floor(avatar.sprite.x / this.tileSize), Math.floor(avatar.sprite.y / this.tileSize)));
      if (avatar.sprite.visible) plates.push(avatar.plate);
    }
    if (!this.player || !this.world) {
      return;
    }

    this.atmosphere?.update(this.player, this.remotes.values(), this.roofs);
    this.npcs?.update(time, delta, this.roofs, this.player.sprite, plates);
    layoutNames(plates, this.player.sprite);
    this.journal?.update(this.player.sprite, time);
    const tileX = Math.floor(this.player.sprite.x / this.tileSize);
    const tileY = Math.floor(this.player.sprite.y / this.tileSize);
    const keep = this.drawViewport(this.player.sprite.x, this.player.sprite.y);
    this.treeLayer.reveal(this.player.sprite.x, this.player.sprite.y, this.tileSize);
    this.syncTarget(time);
    this.cullFarChunks(tileX, tileY, keep);
    this.minimap?.update(this.world, tileX, tileY, this.selfColor, this.remoteMarkers());
    const dataKeep = Math.max(
      keep,
      minimapChunkRadius(this.world.chunkSize),
    );
    this.world.releaseFarChunks(tileX, tileY, dataKeep + DATA_KEEP_PADDING_CHUNKS);
  }

  private syncTarget(time: number): void {
    const resting = this.registry.get('vitals')?.rest.kind;
    const paused = isPlayPaused(this.game.registry) || !!resting;
    const use = paused ? null : this.currentTarget();
    let dismantle: ActionTarget | null = null;
    if (!paused && this.player && this.world) {
      const x = Math.floor(this.player.sprite.x / this.tileSize) + this.player.facing.x;
      const y = Math.floor(this.player.sprite.y / this.tileSize) + this.player.facing.y;
      dismantle = dismantleTarget(x, y, this.world.featureAt(x, y), this.world.floorAt(x, y), this.world.rubbleAt(x, y));
      // A player stranded on a single isolated platform can dismantle it and swim.
      const cx = x - this.player.facing.x, cy = y - this.player.facing.y;
      if (!dismantle && isDeck(this.world,cx,cy) && bridgeMask(this.world,cx,cy) === 0) {
        dismantle = dismantleTarget(cx, cy, this.world.featureAt(cx,cy), this.world.floorAt(cx,cy));
      }
    }
    const loot = use?.action === ActionKind.Loot ? this.world?.rubbleAt(use.x, use.y) : null;
    const tile = !paused && this.player && !isTextEntry(document.activeElement)
      ? {x: Math.floor(this.player.sprite.x / this.tileSize), y: Math.floor(this.player.sprite.y / this.tileSize)} : null;
    const count = tile ? this.roofs?.tilesAbove(tile.x, tile.y) : 0;
    const roofPlan = tile && count ? this.roofs?.confirmationAt(tile.x, tile.y) : undefined;
    const progress = this.removal.update(time, !!this.roofKey?.isDown, count && !this.gatherBusy ? tile : null, roofPlan);
    if (use?.kind === 'torch') dismantle = null;
    const human=tile?this.npcs?.nearby(tile.x,tile.y,this.roofs):undefined;
    const bed=use && ['bed','soft-bed','royal-bed'].includes(use.kind);
    const uproot = use?.kind === 'uproot' && !this.gatherBusy && tile ? use : null;

    const tick = this.atmosphere?.worldTick ?? 0;
    if (time >= this.nextDryCheck) {
      this.nextDryCheck = time+500;
      for (const [sprite, state] of this.drying) {
        if (tick < state.due) continue;
        sprite.setTexture(state.key);
        this.drying.delete(sprite);
      }
    }
    const batch = use?.kind.startsWith('yard-') ? this.world?.batchAt(use.x,use.y) : null;
    const cancel = batch && use?.kind === 'yard-wait' && !this.gatherBusy ? use : null;
    const clearing = this.uprooting.update(time, this.uprootDown, uproot ?? cancel, cancel?.kind);
    const manual = this.threshing;
    if (manual && (!tile || tile.x!==manual.x || tile.y!==manual.y)) manual.request.abort();
    const hints = [
      batch && yardStatus(batch,tick),
      manual && 'Ручной обмолот · '+Math.min(100,Math.floor((performance.now()-manual.start)/50))+'%',
      clearing && (cancel ? 'Отмена сушки · ' : 'Удаление посева · ') + Math.floor(clearing * 100) + '%',
      progress && 'Разбор крыши · ' + Math.floor(progress * 100) + '% · Черепица × ' + count,
      loot && 'Черепица × ' + loot,
    ].filter(Boolean);
    this.dismantleHint?.setVisible(hints.length > 0).setText(hints.join('\n'));
    this.paintHighlight(loot ? use : dismantle ?? use);
    const action = this.shortcuts?.takeAction();
    if (clearing === 1 && cancel) this.performAction({...cancel,kind:'yard-cancel'},true);
    if (action === 'hand-thresh' && tile) {
      if (!this.registry.get('hasDrySheaf')) {
        this.showNotice('Для ручного обмолота нужен сухой сноп');
        return;
      }
      this.performAction({...tile,kind:action,action:ActionKind.Gather},false);
      return;
    }
    if (use && batch) {
      if (action === 'collect' && batch.done) this.performAction({...use,kind:'yard-take'},false);
      if (action === 'dismantle' && !batch.count && !batch.done) this.performAction({...use,kind:'yard-remove'},true);
      if (action === 'use') {
        if (use.kind === 'yard-idle') this.showNotice(batch.count ? 'Нужен молотильный цеп' : 'Тюк соломы');
        else if (use.kind !== 'yard-wait') this.performAction(use,false);
      }
      if (action === 'collect' || action === 'dismantle' || action === 'use') return;
    }
    if (clearing === 1 && uproot) this.performAction(uproot, true);
    if (resting) {
      if (action === 'use' || action === 'wake') this.channel?.rest('wake');
      return;
    }
    if (action==='bed'&&bed&&use){this.channel?.housing('toggle',undefined,use.x,use.y);return}
    if (tile && (action==='talk'||action==='use'&&!use&&human)){
      let target=human?.id;
      const dist=(x:number,y:number)=>Math.hypot(Math.floor(x/this.tileSize)-tile.x,Math.floor(y/this.tileSize)-tile.y);
      let best=human?dist(human.x,human.y):2.01;
      if(action==='talk')for(const remote of this.latestRemotes){
        const d=dist(remote.x,remote.y);
        if(d<=best&&d<=2&&!this.roofs?.hiddenAt(Math.floor(remote.x/this.tileSize),Math.floor(remote.y/this.tileSize))){
          target=remote.playerId;
          best=d;
        }
      }
      if(!target)this.showNotice('Подойдите ближе');
      else if(this.talking.has(target))this.showNotice('Собеседник занят');
      else this.channel?.housing('talk',target);
      return;
    }
    if (action === 'sit' || action === 'sleep') {
      if (!this.gatherBusy && this.player && this.channel) {
        const { x, y } = this.player.sprite;
        this.channel.move(x, y);
        this.channel.rest(action);
      }
      return;
    }
    if (progress === 1 && tile && roofPlan) {
      this.performAction({...tile, action: ActionKind.RemoveRoof, kind: 'roof-tile', roofPlan}, true);
    } else if (progress > 0) return;
    else if (action === 'use' && use && use.kind !== 'uproot') this.performAction(use, false);
    else if (action === 'dismantle' && dismantle) this.performAction(dismantle, true);
  }

  private currentTarget(): ActionTarget | null {
    if (!this.player || !this.world) {
      return null;
    }
    const cx = Math.floor(this.player.sprite.x / this.tileSize);
    const cy = Math.floor(this.player.sprite.y / this.tileSize);
    for (const {x,y} of [{x: cx + this.player.facing.x, y: cy + this.player.facing.y}, {x: cx, y: cy}]) {
      if (this.world.torchAt(x,y) && !this.world.rubbleAt(x,y) && (!this.world.featureAt(x,y) || cy > y))
        return {action: ActionKind.Strike, x, y, kind: 'torch'};
    }
    const x = cx + this.player.facing.x, y = cy + this.player.facing.y;
    const batch = this.world.batchAt(x,y);
    if (batch && !this.world.rubbleAt(x,y)) {
      return {x,y,action:ActionKind.Gather,kind:yardAction(batch,this.atmosphere?.worldTick ?? 0,this.registry.get('mainHand'))};
    }
    if (this.world.getTileAt(x,y) === TileType.Grass && !this.world.hasTreeAt(x,y) &&
        !this.world.featureAt(x,y) && !this.world.floorAt(x,y) && !this.world.rubbleAt(x,y)) {
      const farm = farmTarget(x,y,this.world.floraAt(x,y),this.registry.get('mainHand'));
      if (farm) return farm;
    }
    return actionTarget(
      (x, y) => this.world?.floorAt(x, y) ? null : this.world?.floraAt(x, y) ?? null,
      (x, y) => this.world?.hasTreeAt(x, y) ?? false,
      (x, y) => this.world?.getTileAt(x, y) ?? TileType.Grass,
      Math.floor(this.player.sprite.x / this.tileSize),
      Math.floor(this.player.sprite.y / this.tileSize),
      this.player.facing,
      (x, y) => this.world?.featureAt(x, y) ?? null,
      (x, y) => this.world?.rubbleAt(x, y) ?? null,
    );
  }

  private paintHighlight(target: ActionTarget | null): void {
    this.highlight?.clear();
    if (!target || !this.highlight) {
      return;
    }
    this.highlight.lineStyle(2, 0xffe08a, 1);
    this.highlight.strokeRect(target.x * this.tileSize, target.y * this.tileSize, this.tileSize, this.tileSize);
  }

  private async performAction(target: ActionTarget, dismantling: boolean): Promise<void> {
    const session = this.game.registry.get(playSessionKey) as PlaySession | undefined;
    if (!session || !this.channel || !this.player || !this.world || isTextEntry(document.activeElement) || this.gatherBusy) return;
    if (target.action === ActionKind.Strike || target.kind === 'yard-hit' || farmActions.has(target.kind)) this.player.pose.strike(this.player.facing);
    this.gatherBusy = true;
    const refresh = () => {
      this.journal?.reconnect();
      session.onRefreshInventory();
    };
    try {
      const state = await confirmActionPosition(this.channel, this.player.sprite, this.tileSize);
      if (!this.alive || isPlayPaused(this.game.registry) || isTextEntry(document.activeElement)) return;
      if (state !== 'confirmed') {
        this.showNotice(state === 'moved' ? 'Позиция изменилась' : 'Не удалось подтвердить позицию', true);
        return;
      }
      if (target.action === ActionKind.Open) {
        // A remote collapse can bury the object while waiting for the ack.
        if (this.world.featureAt(target.x, target.y) !== target.kind || this.world.rubbleAt(target.x, target.y)) return;
        if (restSpot(target.kind)) {
          this.channel.rest(target.kind,target.x,target.y);
          return;
        }
        if (target.kind === AssetKey.Workbench) {
          session.onToggleCraft({ x: target.x, y: target.y });
          return;
        }
        const {x, y} = this.player.sprite;
        const adjacent = nearbyChests(Math.floor(x / this.tileSize), Math.floor(y / this.tileSize),
          (tx, ty) => this.world?.rubbleAt(tx, ty) ? null : this.world?.featureAt(tx, ty) ?? null);
        this.game.registry.set(storageOpen, true);
        session.onOpenChest({x: target.x, y: target.y}, adjacent);
        return;
      }
      if (target.kind==='hand-thresh') {
        this.threshing = {start:performance.now(), x:target.x, y:target.y,request:new AbortController()};
      }
      const body = {x: target.x, y: target.y, kind: target.kind};
      const sendAction = {
        [ActionKind.RemoveRoof]: () => removeRoof(session.gameId, target.x, target.y, target.roofPlan!),
        [ActionKind.Loot]: () => lootRubble(session.gameId, target.x, target.y),
        [ActionKind.Door]: () => toggleDoor(session.gameId, body),
        [ActionKind.Gather]: () => gatherFlower(session.gameId, body, this.threshing?.request.signal),
        [ActionKind.Strike]: () => strikeTree(session.gameId, body),
      };
      const result = await sendAction[target.action]();
      if (!this.alive) return;
      if (!result.ok) {
        if (result.code === 'unknown' || result.code === 'roof_changed') refresh();
        if (target.kind.startsWith('yard-') || target.kind==='hand-thresh') {
          const needsFresh = this.world.batchAt(target.x,target.y)?.kind==='drying-rack';
          this.showNotice(this.threshing?.request.signal.aborted ? 'Обмолот прерван' :
            result.code==='missing_item' ? needsFresh ? 'Нужны свежие снопы' : 'Нужны сухие снопы' :
            result.code==='placement_blocked' ? 'Проверьте загрузку и завалы' : result.message,true);
        } else if (farmActions.has(target.kind)) {
          this.showNotice(result.code === 'missing_item' ? 'Нужно зерно пшеницы' :
            result.code === 'placement_blocked' ? 'Нужна свободная земля и чистые соседние клетки' : result.message, true);
        } else if (target.kind === 'berries' || target.kind === 'torch' || dismantling || target.action === ActionKind.Loot || target.action === ActionKind.Door || result.code === 'unknown') {
          this.showNotice(target.action === ActionKind.RemoveRoof && result.code === 'bag_full'
            ? 'Освободите место для всей черепицы' : result.message, true);
        }
        return;
      }
      if (typeof result.data.capacity === 'number') {
        session.onInventory({
          mainHand: result.data.mainHand,
          bagVersion: result.data.bagVersion ?? 0,
          capacity: result.data.capacity,
          slots: result.data.slots ?? [],
        });
      }
      if (target.kind==='hand-thresh') this.showNotice('Зерно +3 · Солома +1');
      else this.applyMapCells(result.data.cell, result.data.cells);
      if (target.kind==='yard-hit') {
        for (let i=0;i<9;i++) {
          const straw = this.add.rectangle((target.x+.5)*this.tileSize,(target.y+.5)*this.tileSize,4,2,
            i%2 ? 0xffde7a : 0xeaa338).setDepth(6);
          this.tweens.add({targets:straw,x:straw.x+Phaser.Math.Between(-18,18), y:straw.y-Phaser.Math.Between(6,22),
            angle:i*90,alpha:0,duration:420,onComplete:()=>straw.destroy()});
        }
      }
      if (farmActions.has(target.kind)) {
        const state = result.data.cell.layers.flora;
        if (state === 'wheat-ripe' || (target.kind === 'till' && !state) ||
            (target.kind === 'clear-stubble' && state === 'stubble')) this.showNotice('Работа ещё не закончена');
        if (state === 'stubble') this.showNotice('Сноп пшеницы +1');
      }
      if (target.kind==='berries') this.showNotice('Ягоды · до +25 сытости');
      if (target.action === ActionKind.RemoveRoof) {
        this.showNotice('Крыша снята · +' + (1 + (result.data.cells?.length ?? 0)) + ' шт. черепицы');
      }
      if (target.action === ActionKind.Loot) {
        const left = Number(result.data.cell.layers.rubble ?? 0);
        this.showNotice(left ? 'В завале осталось ' + left + ' шт. черепицы' : 'Завал расчищен');
      }
    } catch {
      if (this.alive) refresh();
    } finally {
      this.threshing = undefined;
      this.gatherBusy = false;
    }
  }

  private showNotice(message: string, error = false): void {
    this.notice?.destroy();
    const notice = this.add.text(this.cameras.main.width / 2, 24, message, {
      fontSize: '16px', color: '#ffffff', backgroundColor: error ? '#592a21' : '#20342b',
      padding: { x: 10, y: 6 },
    }).setOrigin(0.5, 0).setScrollFactor(0).setDepth(101);
    this.notice = notice;
    this.time.delayedCall(2000, () => {
      if (this.notice === notice) {
        notice.destroy();
        this.notice = undefined;
      }
    });
  }

  private applyMapCells(primary: MapCell, extra: MapCell[] = []): void {
    if (!this.alive || !this.world) return;
    const dirty = new Map<string, {cx: number; cy: number}>();
    let collapseVisible = false;
    let structure = false;
    let collision = false;
    let changed = false;
    for (const cell of this.journal?.acceptBatch(primary, extra) ?? []) {
      const {x, y, layers} = cell;
      if (layers.rubble && !this.world.rubbleAt(x, y)) {
        collapseVisible ||= layers.roof === null && this.cameras.main.worldView.contains(x * this.tileSize, y * this.tileSize);
      }
      const removedChest = layers.feature === null && this.world.featureAt(x, y) === 'chest';
      this.world.applyCell(cell);
      if (removedChest) this.game.events.emit(storageChanged, chestID(cell));
      changed = true;
      collision ||= blocksMovement(layers.feature) || 'floor' in layers;
      structure ||= 'feature' in layers || 'roof' in layers;
      if (Object.keys(layers).some(name => visualLayers[name])) {
        for (const chunk of this.world.affectedChunks(x, y)) dirty.set(chunk.cx + ',' + chunk.cy, chunk);
      }
    }
    if (!changed) return;
    this.game.events.emit(interactionMapChanged, this.world);
    if (collapseVisible) this.showNotice('Крыша обрушилась · Разберите завал', true);
    if (structure) this.roofs?.invalidate();
    if (collision) this.player?.resolveOverlap();
    for (const {cx,cy} of dirty.values()) this.redrawChunk(cx, cy);
    this.game.events.emit(placementChanged);
    this.paintDurability();
  }

  private paintDurability(): void {
    const graphics = this.durabilityBars;
    const world = this.world;
    if (!graphics || !world) {
      return;
    }
    graphics.clear();
    const barWidth = this.tileSize - 8;
    for (const cell of world.damagedCells()) {
      if (world.rubbleAt(cell.x, cell.y)) continue;
      const ratio = Math.min(1, cell.remaining / cell.max);
      const x = cell.x * this.tileSize + 4;
      const tree = world.hasTreeAt(cell.x, cell.y);
      const feature = world.featureAt(cell.x, cell.y);
      const tall = isWall(feature) || isDoor(feature) || feature === AssetKey.WoodPost;
      const y = cell.y * this.tileSize - (tall ? 30 : tree ? 56 : 8);
      graphics.fillStyle(0x172119, 1);
      graphics.fillRect(x - 2, y - 2, barWidth + 4, 8);
      graphics.fillStyle(fillColor(ratio), 1);
      graphics.fillRect(x, y, Math.max(1, Math.round(barWidth * ratio)), 4);
    }
  }

  private redrawChunk(cx: number, cy: number): void {
    const key = `${cx},${cy}`;
    const visuals = this.chunkVisuals.get(key);
    if (!visuals) {
      return;
    }
    visuals.forEach((visual) => visual.destroy());
    this.chunkVisuals.delete(key);
    this.drawChunkIfNeeded(cx, cy);
  }

  private publishPosition(now: number): void {
    if (!this.player || !this.channel) {
      return;
    }
    const x = this.player.sprite.x;
    const y = this.player.sprite.y;
    if (Math.hypot(x - this.lastSentX, y - this.lastSentY) >= 0.5) {
      this.positionDue = true;
    }
    if (!this.positionDue || now - this.lastSentAt < POSITION_INTERVAL_MS) {
      return;
    }
    this.channel.move(x, y);
    this.lastSentX = x;
    this.lastSentY = y;
    this.lastSentAt = now;
    this.positionDue = false;
  }

  private syncRemotes(): void {
    const world = this.world;
    if (!this.remotesDirty || !world) {
      return;
    }
    this.remotesDirty = false;
    const alive = new Set(this.latestRemotes.map((player) => player.playerId));
    for (const [id, avatar] of this.remotes) {
      if (alive.has(id)) {
        continue;
      }
      avatar.destroy();
      this.remotes.delete(id);
    }
    for (const player of this.latestRemotes) {
      const existing = this.remotes.get(player.playerId);
      if (existing) {
        existing.pose.rest = player.rest;
        existing.pose.mainHand = player.mainHand ?? '';
        existing.moveTo(player.x, player.y);
        continue;
      }
      this.remotes.set(
        player.playerId,
        new RemoteAvatar({
          scene: this,
          x: player.x,
          y: player.y,
          login: player.login,
          tileSize: this.tileSize,
          world,
        }),
      );
      this.remotes.get(player.playerId)!.pose.rest = player.rest;
      this.remotes.get(player.playerId)!.pose.mainHand = player.mainHand ?? '';
    }
  }

  private remoteMarkers(): MinimapMarker[] {
    // Draw players last so a coincident NPC cannot hide a player's colour.
    const markers = this.npcs?.humanMarkers() ?? [];
    for (const player of this.latestRemotes) {
      markers.push({
        tileX: Math.floor(player.x / this.tileSize),
        tileY: Math.floor(player.y / this.tileSize),
        color: player.color,
      });
    }
    return markers.filter(m => !this.roofs?.hiddenAt(m.tileX, m.tileY));
  }

  private drawViewport(x: number, y: number): number {
    if (!this.world) return 0;
    const { width, height } = this.cameras.main;
    const chunkPx = this.world.chunkSize * this.tileSize;
    const bounds = visibleChunks(x, y, width, height, chunkPx, this.tileSize);
    for (let cy = bounds.top; cy <= bounds.bottom; cy++) {
      for (let cx = bounds.left; cx <= bounds.right; cx++) this.drawChunkIfNeeded(cx, cy);
    }
    return Math.ceil((Math.max(width, height) / 2 + 2 * this.tileSize) / chunkPx);
  }

  private drawChunkIfNeeded(cx: number, cy: number): void {
    if (!this.world) {
      return;
    }

    const key = `${cx},${cy}`;
    if (this.chunkVisuals.has(key)) {
      return;
    }

    const { chunk } = this.world.ensureChunk(cx, cy);
    const size = this.world.chunkSize;
    const originTileX = cx * size;
    const originTileY = cy * size;
    const pixelSize = size * this.tileSize;
    const chunkTexture = this.add
      .renderTexture(originTileX * this.tileSize, originTileY * this.tileSize, pixelSize, pixelSize)
      .setOrigin(0, 0)
      .setDepth(0);
    chunkTexture.texture.setFilter(Phaser.Textures.FilterMode.NEAREST);

    const visuals: ChunkVisuals = [chunkTexture];
    const stamp = this.make.image({ key: AssetKey.Grass, add: false }).setOrigin(0.5, 0.5);
    const drawStamp = (textureKey: string, lx: number, ly: number, angle: number) => {
      stamp.setTexture(textureKey);
      stamp.setDisplaySize(this.tileSize, this.tileSize);
      stamp.setAngle(angle);
      chunkTexture.draw(
        stamp,
        lx * this.tileSize + this.tileSize / 2,
        ly * this.tileSize + this.tileSize / 2,
      );
    };

    for (let ly = 0; ly < size; ly += 1) {
      for (let lx = 0; lx < size; lx += 1) {
        const tx = originTileX + lx;
        const ty = originTileY + ly;
        const visual = resolveTerrainVisual(this.world, tx, ty);
        const hash = variation(this.world.seed, tx, ty);
        if (visual.key === AssetKey.Grass || visual.key === AssetKey.Stone || visual.key === AssetKey.StoneShards) {
          drawStamp(grassKey(grassTone(this.world.seed, tx, ty), hash % VARIANTS), lx, ly, 0);
          if (visual.key === AssetKey.Stone) {
            drawStamp(rockKey(hash % ROCK_VARIANTS), lx, ly, 0);
          } else if (visual.key === AssetKey.StoneShards) {
            // V3 shards are always in the inner ring.
            const nearRock = this.world.generatorVersion === 3 || [-1, 0, 1].some((dy) => [-1, 0, 1].some((dx) =>
              lx + dx >= 0 && lx + dx < size &&
              chunk.tiles[(ly + dy) * size + lx + dx] === TileType.Stone));
            if ((hash >>> 8) % 100 < (nearRock ? 80 : 25)) {
              drawStamp(shardKey((hash >>> 16) % VARIANTS), lx, ly, 0);
            }
          }
        } else {
          const ripple = visual.key === AssetKey.Water && hash % 9 === 0;
          drawStamp(ripple ? AssetKey.WaterRipple : visual.key, lx, ly, visual.angle);
          visual.extraTips?.forEach((angle) => drawStamp(INNER_TIP, lx, ly, angle));
          if (!chunk.flora[ly * size + lx] && hash % 16 === 0 && !isDeck(this.world, tx, ty)) {
            const sparkle = this.add.sprite((tx + 0.5) * this.tileSize, (ty + 0.5) * this.tileSize, GLINT + '-0')
              .setDisplaySize(this.tileSize, this.tileSize)
              .setDepth(1)
              .play({ key: GLINT, startFrame: (hash >>> 8) % 8 });
            visuals.push(sparkle);
          }
        }

        const feature = chunk.features[ly * size + lx];
        const floor = this.world.floorAt(tx, ty);
        if (floor === 'wood-bridge') {
          drawStamp(bridgeFrame(bridgeMask(this.world, tx, ty), feature === 'bridge-post'), lx, ly, 0);
        } else if (floor === 'rug') drawStamp(floor,lx,ly,0);
        else if (floor) drawStamp(buildingFrame(floor, 0, hash), lx, ly, 0);
        const batch = feature && this.world.batchAt(tx,ty);
        if (batch) {
          if (tx===batch.x && ty===batch.y) {
            const tick = this.atmosphere?.worldTick ?? 0;
            const image = this.add.image(tx*this.tileSize,ty*this.tileSize,yardFrame(batch,tick)).setOrigin(0).setDepth(1);
            visuals.push(image);
            if (batch.due>tick) {
              this.drying.set(image,{due:batch.due,key:yardFrame(batch,batch.due)});
              image.once('destroy',()=>this.drying.delete(image));
            }
          }
        } else if (feature === 'window') {
          drawStamp(feature,lx,ly,0);
        } else if (feature && (isWall(feature) || isDoor(feature))) {
          this.drawBuilding(visuals, this.world, tx, ty, feature, hash);
        } else if (feature === 'bridge-post') {
          if (!floor) drawStamp(bridgeFrame(32), lx, ly, 0);
        } else if (feature === AssetKey.WoodPost) {
          const foot = (ty + 1) * this.tileSize;
          visuals.push(this.add.image((tx + 0.5) * this.tileSize, foot, feature)
            .setOrigin(0.5, 1).setDepth(actorDepth(foot)));
        } else if (feature && (feature === 'chest' || feature === 'workbench' || isFurnishing(feature))) {
          drawStamp(feature, lx, ly, 0);
        } else if (chunk.trees[ly * size + lx]) {
          visuals.push(...this.treeLayer.place(this, tx, ty, this.tileSize, hash));
        } else if (!floor) {
          const floraKind = chunk.flora[ly * size + lx];
          if ((floraKind?.startsWith('wheat-') && floraKind !== 'wheat-cut') || floraKind === 'stubble') {
            drawStamp(AssetKey.Tilled, lx, ly, 0);
          }
          if (floraKind === 'wheat-heading' || floraKind === 'wheat-ripe' || floraKind === 'wild-wheat') {
            const foot = (ty + 1) * this.tileSize;
            const ears = this.add.image((tx + 0.5) * this.tileSize, foot, FLORA_ASSET[floraKind])
              .setOrigin(0.5, 1).setFlipX(!!(hash & 1)).setDepth(actorDepth(foot)).setAngle(-2);
            // Keep the near stalks in front of feet even at equal actor depth.
            const stalks = this.add.image(ears.x,foot,FLORA_ASSET[floraKind])
              .setOrigin(0.5,1).setAngle(-2).setFlipX(ears.flipX).setCrop(0,26,32,14).setDepth(actorDepth(foot+16));
            ears.setCrop(0,0,32,26).setDepth(actorDepth(foot-12));
            visuals.push(ears,stalks);
            const sway = this.tweens.add({targets: [ears, stalks], angle: 3, duration: 1450 + hash % 550,
              ease: 'Sine.easeInOut', yoyo: true, repeat: -1, delay: hash % 800});
            ears.once('destroy', () => sway.remove());
          } else if (wildBerries(floraKind,tx,ty)) drawStamp(AssetKey.Berries, lx, ly, 0);
          else if (floraKind) {
            drawStamp(FLORA_ASSET[floraKind], lx, ly, 0);
          }
        }
        if (this.world.rubbleAt(tx, ty)) {
          const foot = (ty + 1) * this.tileSize;
          // Keep walkable piles under the player, but above buried props.
          const depth = feature === AssetKey.WoodPost ? actorDepth(foot) : 2;
          const offset = feature ? 3 : (hash >>> 8) % 10;
          visuals.push(this.add.image((tx + 0.5) * this.tileSize, foot - offset, AssetKey.Rubble)
            .setOrigin(0.5, 1).setFlipX(!!(hash & 1)).setDepth(depth));
        }
      }
    }

    stamp.destroy();
    this.chunkVisuals.set(key, visuals);
  }

  private drawBuilding(visuals: ChunkVisuals, world: ChunkWorld, x: number, y: number, kind: string, hash: number) {
    const size = this.tileSize;
    const px = x * size;
    const py = y * size;
    const mask = wallMask(world.featureAt.bind(world), x, y);
    // Continue the boards up to the 12 px wide side beam.
    if (!world.floorAt(x, y)) {
      for (const dx of [-1, 1]) {
        const neighbor = world.floorAt(x + dx, y);
        if (!neighbor) continue;
        const edge = this.add.image(px, py, buildingFrame(neighbor, 0, hash))
          .setOrigin(0).setDisplaySize(size, size)
          .setCrop(dx < 0 ? 0 : 22, 0, 10, 32).setDepth(1);
        visuals.push(edge);
      }
    }

    // Side doors sit lower than the top beam. Extend the upper rail and
    // trim the matching strip on the supporting wall below the doorway.
    const sideDoor = kind.startsWith('wood-door-v');
    const depth = actorDepth(py + size);
    if (sideDoor) {
      visuals.push(this.add.image(px, py - 22, 'wall/05')
        .setOrigin(0).setCrop(0, 0, 32, 10).setDepth(depth));
    }
    const wall = this.add.image(px, py, buildingFrame(kind, mask))
      .setOrigin(0, (sideDoor ? 12 : 22) / 64)
      .setDisplaySize(size, size * 2).setDepth(depth);
    if (world.featureAt(x, y - 1)?.startsWith('wood-door-v')) wall.setCrop(0, 10, 32, 54);
    visuals.push(wall);
  }

  private cullFarChunks(tileX: number, tileY: number, keepRadiusChunks: number): void {
    if (!this.world) {
      return;
    }

    const { cx, cy } = this.world.worldToChunk(tileX, tileY);

    for (const key of [...this.chunkVisuals.keys()]) {
      const [chunkX, chunkY] = key.split(',').map(Number) as [number, number];
      if (
        Math.abs(chunkX - cx) > keepRadiusChunks ||
        Math.abs(chunkY - cy) > keepRadiusChunks
      ) {
        const visuals = this.chunkVisuals.get(key);
        visuals?.forEach((visual) => visual.destroy());
        this.chunkVisuals.delete(key);
      }
    }
  }
}

const textEntryTags: Record<string, true> = {
  INPUT: true,
  TEXTAREA: true,
  SELECT: true,
};

function fillColor(ratio: number): number {
  const found = barFill.find((step) => ratio > step.min);
  return found?.color ?? barFill[barFill.length - 1].color;
}

function isTextEntry(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && (textEntryTags[target.tagName] === true || target.isContentEditable);
}
