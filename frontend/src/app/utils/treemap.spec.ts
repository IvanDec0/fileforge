import { describe, expect, it } from 'vitest';

import { layoutTreemap, type TreemapItem } from './treemap';

interface TestItem extends TreemapItem {
  label?: string;
}

function items(values: [string, number][]): TestItem[] {
  return values.map(([key, value]) => ({ key, value }));
}

function geometryArea(rect: { width: number; height: number }): number {
  return rect.width * rect.height;
}

function overlapArea(
  left: { x: number; y: number; width: number; height: number },
  right: { x: number; y: number; width: number; height: number },
): number {
  const xOverlap = Math.max(
    0,
    Math.min(left.x + left.width, right.x + right.width) - Math.max(left.x, right.x),
  );
  const yOverlap = Math.max(
    0,
    Math.min(left.y + left.height, right.y + right.height) - Math.max(left.y, right.y),
  );

  return xOverlap * yOverlap;
}

function expectInsideBounds(
  rects: ReturnType<typeof layoutTreemap<TestItem>>,
  width: number,
  height: number,
): void {
  const epsilon = 1e-6;
  for (const rect of rects) {
    expect(Number.isFinite(rect.x)).toBe(true);
    expect(Number.isFinite(rect.y)).toBe(true);
    expect(Number.isFinite(rect.width)).toBe(true);
    expect(Number.isFinite(rect.height)).toBe(true);
    expect(rect.x).toBeGreaterThanOrEqual(-epsilon);
    expect(rect.y).toBeGreaterThanOrEqual(-epsilon);
    expect(rect.width).toBeGreaterThanOrEqual(0);
    expect(rect.height).toBeGreaterThanOrEqual(0);
    expect(rect.x + rect.width).toBeLessThanOrEqual(width + epsilon);
    expect(rect.y + rect.height).toBeLessThanOrEqual(height + epsilon);
  }
}

describe('layoutTreemap', () => {
  it('returns an empty layout for empty input or invalid dimensions', () => {
    expect(layoutTreemap([], 100, 100)).toEqual([]);
    expect(layoutTreemap(items([['a', 10]]), 0, 100)).toEqual([]);
    expect(layoutTreemap(items([['a', 10]]), 100, 0)).toEqual([]);
    expect(layoutTreemap(items([['a', 10]]), -10, 100)).toEqual([]);
    expect(layoutTreemap(items([['a', 10]]), Number.NaN, 100)).toEqual([]);
    expect(layoutTreemap(items([['a', 10]]), 100, Number.POSITIVE_INFINITY)).toEqual([]);
  });

  it('fills the whole container for a single item', () => {
    const rects = layoutTreemap(items([['only', 42]]), 320, 180);

    expect(rects).toHaveLength(1);
    expect(rects[0].item.key).toBe('only');
    expect(rects[0].x).toBe(0);
    expect(rects[0].y).toBe(0);
    expect(rects[0].width).toBeCloseTo(320, 6);
    expect(rects[0].height).toBeCloseTo(180, 6);
    expect(rects[0].area).toBeCloseTo(320 * 180, 6);
  });

  it('omits zero, negative and non-finite values and keeps deterministic order', () => {
    const input = items([
      ['zero', 0],
      ['negative', -5],
      ['nan', Number.NaN],
      ['infinite', Number.POSITIVE_INFINITY],
      ['b', 10],
      ['a', 10],
      ['big', 30],
    ]);
    const originalOrder = input.map((entry) => entry.key);

    const rects = layoutTreemap(input, 200, 100);

    expect(rects.map((rect) => rect.item.key)).toEqual(['big', 'a', 'b']);
    expect(input.map((entry) => entry.key)).toEqual(originalOrder);
    const again = layoutTreemap(input, 200, 100);
    expect(again.map((rect) => rect.item.key)).toEqual(['big', 'a', 'b']);
  });

  it('keeps proportional areas, fills the container and never overlaps', () => {
    const input = items([
      ['a', 60],
      ['b', 30],
      ['c', 7],
      ['d', 3],
    ]);
    const width = 400;
    const height = 300;
    const rects = layoutTreemap(input, width, height);
    const totalValue = 100;
    const totalArea = width * height;

    expect(rects).toHaveLength(4);
    expectInsideBounds(rects, width, height);

    let areaSum = 0;
    for (const rect of rects) {
      const expectedArea = (rect.item.value / totalValue) * totalArea;
      areaSum += geometryArea(rect);
      expect(geometryArea(rect)).toBeCloseTo(expectedArea, 4);
      expect(rect.area).toBeCloseTo(expectedArea, 4);
    }
    expect(areaSum).toBeCloseTo(totalArea, 4);

    for (let i = 0; i < rects.length; i += 1) {
      for (let j = i + 1; j < rects.length; j += 1) {
        expect(overlapArea(rects[i], rects[j])).toBeLessThan(1e-6);
      }
    }
  });

  it('squarifies equal items instead of producing long slices', () => {
    const equal = items([
      ['a', 1],
      ['b', 1],
      ['c', 1],
      ['d', 1],
      ['e', 1],
      ['f', 1],
    ]);
    const rects = layoutTreemap(equal, 300, 300);

    expect(rects).toHaveLength(6);
    expectInsideBounds(rects, 300, 300);
    for (const rect of rects) {
      const aspect = Math.max(rect.width / rect.height, rect.height / rect.width);
      expect(aspect).toBeLessThanOrEqual(2);
    }
  });

  it('handles a tall container and tiny values without NaN or bounds drift', () => {
    const input = items([
      ['huge', 1_000_000],
      ['tiny-a', 1],
      ['tiny-b', 1],
      ['mid', 500],
    ]);
    const width = 120;
    const height = 500;
    const rects = layoutTreemap(input, width, height);

    expect(rects.map((rect) => rect.item.key)).toEqual(['huge', 'mid', 'tiny-a', 'tiny-b']);
    expectInsideBounds(rects, width, height);
    for (const rect of rects) {
      expect(Number.isFinite(rect.width)).toBe(true);
      expect(Number.isFinite(rect.height)).toBe(true);
      expect(rect.width).toBeGreaterThan(0);
      expect(rect.height).toBeGreaterThan(0);
    }
    const areaSum = rects.reduce((sum, rect) => sum + geometryArea(rect), 0);
    expect(areaSum).toBeCloseTo(width * height, 3);
    for (let i = 0; i < rects.length; i += 1) {
      for (let j = i + 1; j < rects.length; j += 1) {
        expect(overlapArea(rects[i], rects[j])).toBeLessThan(1e-6);
      }
    }
  });

  it('is deterministic for tied values and preserves input extras', () => {
    const first = layoutTreemap<TestItem>(
      [
        { key: 'same-b', value: 10, label: 'B' },
        { key: 'same-a', value: 10, label: 'A' },
      ],
      100,
      100,
    );
    const second = layoutTreemap<TestItem>(
      [
        { key: 'same-a', value: 10, label: 'A' },
        { key: 'same-b', value: 10, label: 'B' },
      ],
      100,
      100,
    );

    expect(first.map((rect) => rect.item.key)).toEqual(['same-a', 'same-b']);
    expect(second.map((rect) => rect.item.key)).toEqual(['same-a', 'same-b']);
    expect(first.map((rect) => rect.item.label)).toEqual(['A', 'B']);
    expect(first.map((rect) => [rect.x, rect.y, rect.width, rect.height])).toEqual(
      second.map((rect) => [rect.x, rect.y, rect.width, rect.height]),
    );
  });
});
