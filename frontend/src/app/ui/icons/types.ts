export type LucideIconTag =
  | 'path'
  | 'rect'
  | 'circle'
  | 'line'
  | 'ellipse'
  | 'polyline'
  | 'polygon';

export type LucideIconNode = [
  tag: LucideIconTag,
  attrs: Readonly<Record<string, string>>,
];

export interface LucideIconData {
  readonly name: string;
  readonly node: readonly LucideIconNode[];
}

export type LucideIconInput = LucideIconData;
