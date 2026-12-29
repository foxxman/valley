import { gameFetch } from '../../auth/gameSession';
import type { Center } from './window';
import { initialPosition, type Position } from './position';
import type { Inventory } from '../inventory/types';
import { mapErrorMessage } from './messages';
import type { MapCell, MapErrorCode, MapJournal, MapResult } from './types';

const knownCodes: Record<string, MapErrorCode> = {
  game_not_found: 'game_not_found',
  unauthorized: 'unauthorized',
  placement_blocked: 'placement_blocked',
  chest_not_empty: 'chest_not_empty',
  roof_changed: 'roof_changed',
  roof_open: 'roof_open',
  roof_large: 'roof_large',
  roof_door: 'roof_door',
  roof_materials: 'roof_materials',
  roof_unsupported: 'roof_unsupported',
  roof_covered: 'roof_covered',
  missing_item: 'missing_item',
  already_taken: 'already_taken',
  need_rest: 'need_rest',
  bag_full: 'bag_full',
  not_in_reach: 'not_in_reach',
  invalid_kind: 'invalid_kind',
};

type ErrorPayload = {
  error?: {
    code?: string;
  };
};

export type Gathered = Inventory & {
  cell: MapCell;
  cells?: MapCell[];
};

export type Struck = {
  broken: boolean;
  cell: MapCell;
  cells?: MapCell[];
  mainHand?: string;
  bagVersion?: number;
  capacity?: number;
  slots?: Inventory['slots'];
};

export async function loadPosition(gameId: string): Promise<MapResult<Position>> {
  const result = await send<Position | null>(`/api/games/${encodeURIComponent(gameId)}/position`);
  if (!result.ok) return result;
  try {
    return { ok: true, data: initialPosition(result.data) };
  } catch {
    return { ok: false, code: 'unknown', status: 200, message: 'Не удалось восстановить позицию' };
  }
}

export function loadMap(gameId: string, { cx, cy }: Center): Promise<MapResult<MapJournal>> {
  return send<MapJournal>(`/api/games/${encodeURIComponent(gameId)}/map?cx=${cx}&cy=${cy}`);
}

export function placeItem(gameId: string, body: { x: number; y: number; slot: number; kind: string; bridgePlan?: string; roofPlan?: string }) {
  return send<Gathered>(`/api/games/${encodeURIComponent(gameId)}/actions/place`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

export function lootRubble(gameId: string, x: number, y: number) {
  return cellAction(gameId, 'loot', x, y);
}

export function removeRoof(gameId: string, x: number, y: number, roofPlan: string) {
  return cellAction(gameId, 'remove-roof', x, y, roofPlan);
}

function cellAction(gameId: string, action: 'loot' | 'remove-roof', x: number, y: number, roofPlan?: string) {
  return send<Gathered>(`/api/games/${encodeURIComponent(gameId)}/actions/${action}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({x, y, roofPlan}),
  });
}

export function gatherFlower(
  gameId: string,
  body: { x: number; y: number; kind: string },
  signal?: AbortSignal,
): Promise<MapResult<Gathered>> {
  return send<Gathered>(`/api/games/${encodeURIComponent(gameId)}/actions/gather`, {
    signal,
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

export function toggleDoor(gameId: string, body: { x: number; y: number; kind: string }) {
  return send<{ cell: MapCell; cells?: never; mainHand?: never; bagVersion?: never; capacity?: never; slots?: never }>(`/api/games/${encodeURIComponent(gameId)}/actions/door`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

export function strikeTree(
  gameId: string,
  body: { x: number; y: number; kind: string },
): Promise<MapResult<Struck>> {
  return send<Struck>(`/api/games/${encodeURIComponent(gameId)}/actions/strike`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

async function send<T>(url: string, init?: RequestInit): Promise<MapResult<T>> {
  let response: Response;
  try {
    response = await gameFetch(url, init);
  } catch {
    return { ok: false, status: 0, code: 'unknown', message: mapErrorMessage.unknown };
  }
  const payload = (await response.json().catch(() => undefined)) as T | ErrorPayload | undefined;
  if (payload === undefined) {
    return { ok: false, status: response.status, code: 'unknown', message: mapErrorMessage.unknown };
  }
  if (!response.ok) {
    const rawCode = isErrorPayload(payload) ? payload.error?.code : undefined;
    const code = (rawCode && knownCodes[rawCode]) || 'unknown';
    return {
      ok: false,
      status: response.status,
      code,
      message: mapErrorMessage[code],
    };
  }
  return { ok: true, data: payload as T };
}

function isErrorPayload(value: unknown): value is ErrorPayload {
  return typeof value === 'object' && value !== null && 'error' in value;
}
