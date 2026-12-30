import type {Reply,WireCommand} from '../trade/types';
import { canReconnect } from '../../auth/gameSession';
import { readVitals, type Vitals, type RestPose } from '../ui/vitals';
import { readSky, type Sky } from '../visual/sky';
import { readNpcSnapshot, type Npc } from '../npc/snapshot';
import type { MapCell } from '../map/types';

export type RemotePlayer = {
  rest?: RestPose;
  mainHand?: string;
  handVersion?: number;
  playerId: string;
  login: string;
  x: number;
  y: number;
  color: number;
};

export type PresenceView = {
  selfColor: number | null;
  players: RemotePlayer[];
};

type Payload = Partial<RemotePlayer> & {
  players?: RemotePlayer[];
  code?: string;
};

type Incoming = {
  type?: string;
  room?: string;
  payload?: unknown;
};

type ChannelOptions = {
  onTrade?:(reply:Reply)=>void;
  onTalking?:(ids:string[])=>void;
  onHousing?: (msg:string)=>void;
  onVitals?: (v: Vitals) => void;
  gameId: string;
  selfId: string;
  x: number;
  y: number;
  onStrike?: (id: string, hand: string, facing: { x: number; y: number }) => void;
  onCorrection?: (x: number, y: number) => void;
  onSky?: (tick: number, sky: Sky) => void;
  onNpcs?: (npcs: Npc[]) => void;
  onPresence: (view: PresenceView) => void;
  onSubscribed: () => void;
  onChest: (x: number, y: number) => void;
  onMapInvalid?: () => void;
  onMap: (cell: MapCell, cells?: MapCell[]) => void;
};

export type GameChannel = {
  housing: (kind:string,id?:string,x?:number,y?:number,command?:WireCommand)=>void;
  rest: (kind:string,x?:number,y?:number) => void;
  syncPosition: (x: number, y: number) => Promise<boolean>;
  move: (x: number, y: number) => void;
  close: () => void;
};

function finiteColor(value: number | undefined): number | undefined {
  if (typeof value !== 'number' || !Number.isFinite(value)) {
    return undefined;
  }
  return value;
}

/** Room prefix matches the backend presence bus (`game:<id>`). */
function gameRoom(gameId: string): string {
  return `game:${gameId}`;
}

export function openGameChannel({ onTrade,onTalking,onHousing,onVitals, gameId, selfId, x, y, onStrike, onCorrection, onSky, onNpcs, onPresence, onMap, onMapInvalid, onSubscribed, onChest }: ChannelOptions): GameChannel {
  const room = gameRoom(gameId);
  const place = { x, y };
  const poses = new Map<string,RestPose>();
  const remotes = new Map<string, RemotePlayer>();
  let selfColor: number | null = null;
  let notify = onPresence;
  let socket: WebSocket | null = null;
  let closed = false;
  let replaced = false;
  let sequence = 0;
  let pending: { id: number; finish: (ok: boolean) => void } | undefined;
  let retry = 0;
  let retryTimer = 0;

  const remember = (player: Partial<RemotePlayer>) => {
    if (!player.playerId || player.playerId === selfId) {
      return;
    }
    if (typeof player.x !== 'number' || typeof player.y !== 'number') {
      return;
    }
    if (!Number.isFinite(player.x) || !Number.isFinite(player.y)) {
      return;
    }
    const previous = remotes.get(player.playerId);
    const color = finiteColor(player.color) ?? previous?.color;
    if (color === undefined) {
      return;
    }
    const gear = (player.handVersion ?? -1) >= (previous?.handVersion ?? 0) ? player : previous;
    remotes.set(player.playerId, {
      ...(poses.has(player.playerId) ? {rest: poses.get(player.playerId)} : {}),
      mainHand: gear?.mainHand,
      handVersion: gear?.handVersion,
      playerId: player.playerId,
      login: player.login || previous?.login || '',
      x: player.x,
      y: player.y,
      color,
    });
  };

  const emit = () => {
    notify({ selfColor, players: [...remotes.values()] });
  };

  const handlers: Record<string, (payload: Payload) => void> = {
    snapshot(payload) {
      onSubscribed();
      const color = finiteColor(payload.color);
      if (color !== undefined) {
        selfColor = color;
      }
      remotes.clear();
      for (const player of payload.players ?? []) {
        remember(player);
      }
      emit();
    },
    rest_pose(payload) {
      const {playerId,kind,x,y} = payload as Partial<RemotePlayer & RestPose>;
      if (!playerId || typeof kind !== 'string' || !Number.isInteger(x) || !Number.isInteger(y)) return;
      if (kind) poses.set(playerId,{kind,x:x!,y:y!});
      else poses.delete(playerId);
      const remote = remotes.get(playerId);
      if (remote) { remember(remote); emit(); }
    },
    equipment(payload) {
      const player = payload.playerId && remotes.get(payload.playerId);
      if (!player) return;
      remember({ ...player, mainHand: payload.mainHand, handVersion: payload.handVersion });
      emit();
    },
    joined(payload) {
      remember(payload);
      emit();
    },
    moved(payload) {
      remember(payload);
      emit();
    },
    left(payload) {
      if (!payload.playerId || payload.playerId === selfId) {
        return;
      }
      poses.delete(payload.playerId);
      remotes.delete(payload.playerId);
      emit();
    },
    error(payload) {
      if (payload.code !== 'replaced') {
        return;
      }
      replaced = true;
      closed = true;
      socket?.close();
    },
  };

  const connect = () => {
    const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
    const next = new WebSocket(`${protocol}//${location.host}/api/ws`);
    socket = next;
    let npcTick = -1;
    next.onopen = () => {
      if (socket !== next) {
        return;
      }
      retry = 0;
      next.send(
        JSON.stringify({
          type: 'subscribe',
          room,
          payload: { x: place.x, y: place.y },
        }),
      );
    };
    next.onmessage = (event) => {
      if (socket !== next || typeof event.data !== 'string') {
        return;
      }
      let message: Incoming;
      try {
        message = JSON.parse(event.data) as Incoming;
      } catch {
        return;
      }
      if (message.room && message.room !== room) {
        return;
      }
      if(message.type==='trade' && message.payload){onTrade?.(message.payload as Reply);return}
      if(message.type==='talking'&&Array.isArray(message.payload)){onTalking?.(message.payload);return}
      if (message.type==='housing' && typeof message.payload==='string'){onHousing?.(message.payload);return}
      if (message.type === 'vitals') {
        const v = readVitals(message.payload);
        if (v) onVitals?.(v);
        return;
      }
      if (message.type === 'npc_snapshot') {
        const packet = readNpcSnapshot(message.payload);
        if (packet && packet.tick > npcTick) {
          npcTick = packet.tick;
          const sky = readSky(message.payload, packet.tick);
          if (sky) onSky?.(packet.tick, sky);
          onNpcs?.(packet.npcs);
        }
        return;
      }
      if (message.type === 'positionCorrection') {
        const point = message.payload as {x: number; y: number; ack?: number} | null;
        if (!point || !Number.isFinite(point.x) || !Number.isFinite(point.y)) return;
        if (pending && pending.id === point.ack) pending.finish(false);
        place.x = point.x;
        place.y = point.y;
        onCorrection?.(point.x, point.y);
        return;
      }
      if (message.type === 'positionAck') {
        if (pending && message.payload === pending.id) pending.finish(true);
        return;
      }
      if (message.type === 'chest') {
        const cell = message.payload as {x: number; y: number} | null;
        if (cell && Number.isInteger(cell.x) && Number.isInteger(cell.y)) onChest(cell.x, cell.y);
        return;
      }
      if (message.type === 'map') {
        const cell = readMapCell(message.payload);
        const extra = (message.payload as {cells?: unknown} | null)?.cells;
        const cells = Array.isArray(extra) ? extra.map(readMapCell) : [];
        if (!cell || !Number.isSafeInteger(cell.revision) || (cell.revision ?? 0) < 1 ||
            (extra !== undefined && !Array.isArray(extra)) ||
            !cells.every((c): c is MapCell => c !== null)) {
          // A damaged batch can be the last event in this room.
          onMapInvalid?.();
          return;
        }
        const { strike } = message.payload as { strike?: { playerId: string; mainHand: string; dx: number; dy: number } };
        if (strike && strike.playerId !== selfId && typeof strike.mainHand === 'string' &&
            Number.isInteger(strike.dx) && Number.isInteger(strike.dy) && Math.abs(strike.dx) + Math.abs(strike.dy) <= 1) {
          onStrike?.(strike.playerId, strike.mainHand, { x: strike.dx, y: strike.dy });
        }
        onMap(cell, cells.length ? cells : undefined);
        return;
      }
      const payload = (message.payload ?? {}) as Payload;
      handlers[message.type ?? '']?.(payload);
    };
    next.onclose = () => {
      if (socket !== next) {
        return;
      }
      pending?.finish(false);
      remotes.clear();
      poses.clear();
      onNpcs?.([]);
      onTalking?.([]);onTrade?.({closed:true});
      selfColor = null;
      emit();
      if (closed || replaced) {
        return;
      }
      retry += 1;
      const reconnect = async () => {
        if (closed || socket !== next) return;
        if (await canReconnect(selfId).catch(() => false)) {
          if (!closed && socket === next) connect();
        } else if (!closed && socket === next) {
          retryTimer = window.setTimeout(reconnect, 5000);
        }
      };
      retryTimer = window.setTimeout(reconnect, Math.min(5000, 500 * retry));
    };
  };

  connect();

  return {
    housing(kind,id,x,y,command){
      if (socket?.readyState===WebSocket.OPEN) socket.send(JSON.stringify({type:'housing',room,payload:{kind,id,x,y,command}}));
    },
    rest(kind,x,y) {
      if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify({type:'rest', room, payload:{kind,x,y}}));
    },
    // An HTTP placement can overtake a movement packet on the socket.
    syncPosition(x, y) {
      const active = socket;
      if (active?.readyState !== WebSocket.OPEN) return Promise.resolve(false);
      pending?.finish(false);
      place.x = x;
      place.y = y;
      const id = ++sequence;
      return new Promise<boolean>(resolve => {
        const finish = (ok: boolean) => {
          window.clearTimeout(timer);
          pending = undefined;
          resolve(ok);
        };
        const timer = window.setTimeout(() => finish(false), 3000);
        pending = {id, finish};
        active.send(JSON.stringify({type: 'position', room, payload: {x, y, ack: id}}));
      });
    },
    move(nextX, nextY) {
      place.x = nextX;
      place.y = nextY;
      if (socket?.readyState !== WebSocket.OPEN) {
        return;
      }
      socket.send(JSON.stringify({ type: 'position', room, payload: { x: nextX, y: nextY } }));
    },
    close() {
      pending?.finish(false);
      closed = true;
      notify = () => undefined;
      window.clearTimeout(retryTimer);
      socket?.close();
      socket = null;
    },
  };
}

function readMapCell(payload: unknown): MapCell | null {
  if (typeof payload !== 'object' || payload === null) {
    return null;
  }
  const body = payload as { x?: unknown; y?: unknown; layers?: unknown; revision?: unknown };
  if (typeof body.x !== 'number' || typeof body.y !== 'number' || !Number.isInteger(body.x) || !Number.isInteger(body.y)) {
    return null;
  }
  if (typeof body.layers !== 'object' || body.layers === null || Array.isArray(body.layers) || !Object.keys(body.layers).length) {
    return null;
  }
  const layers: MapCell['layers'] = {};
  for (const [name, value] of Object.entries(body.layers as Record<string, unknown>)) {
    if (typeof value !== 'string' && value !== null) return null;
    layers[name] = value;
  }
  const cell: MapCell = { x: body.x, y: body.y, layers };
  if (typeof body.revision === 'number') cell.revision = body.revision;
  return cell;
}
