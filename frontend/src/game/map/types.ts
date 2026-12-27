export type MapLayers = Record<string, string | null>;

export type MapCell = {
  revision?: number; // Primary cell of a committed batch only.
  x: number;
  y: number;
  layers: MapLayers;
};

export type MapJournal = {
  revision: number;
  cells: MapCell[];
};

export type MapErrorCode =
  | 'game_not_found'
  | 'unauthorized'
  | 'placement_blocked'
  | 'chest_not_empty'
  | 'roof_changed'
  | 'roof_open'
  | 'roof_large'
  | 'roof_door'
  | 'roof_materials'
  | 'roof_unsupported'
  | 'roof_covered'
  | 'missing_item'
  | 'already_taken'
  | 'need_rest'
  | 'bag_full'
  | 'not_in_reach'
  | 'invalid_kind'
  | 'unknown';

export type MapResult<T> =
  | { ok: true; data: T }
  | { ok: false; status: number; code: MapErrorCode; message: string };
