/** Разрушаемые объекты. Число — полная прочность голой рукой: дерево и постройки 10 ударов, камень 20. */
export const NodeKind = {
  Building: 'building',
  Tree: 'tree',
  Stone: 'stone',
} as const;

export type NodeKind = (typeof NodeKind)[keyof typeof NodeKind];

export const nodeDurability: Record<NodeKind, number> = {
  [NodeKind.Building]: 10,
  [NodeKind.Tree]: 10,
  [NodeKind.Stone]: 20,
};
