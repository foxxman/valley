import type { Human } from '../npc/snapshot';

export type Line = { Slug: string; Name: string; Icon: string; Count: number };
export type Offer = Record<string, number>;
export type Trade = {
  id: string;
  revision: number;
  name: string;
  peer: string;
  message?: string;
  invitation?: boolean;
  waiting?: boolean;
  ready?: boolean;
  otherReady?: boolean;
  stock?: Line[];
  goods?: Line[];
  needs?: Line[];
  give?: Line[];
  take?: Line[];
  agrees?: boolean;
  counter?: Line[];
  npc?: Human;
};
export type Command = {
  action: 'join' | 'cancel' | 'edit' | 'accept' | 'invite';
  give?: Offer;
  take?: Offer;
};
export type WireCommand = Command & { id: string; revision: number };
export type Reply = Trade | { closed: true; message?: string };
export function amounts(lines: Line[] = []): Offer {
  return Object.fromEntries(lines.map((x) => [x.Slug, x.Count]));
}
