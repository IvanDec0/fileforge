export interface TreemapItem {
  readonly key: string;
  readonly value: number;
}

export interface TreemapRect<T extends TreemapItem = TreemapItem> {
  readonly item: T;
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
  readonly area: number;
}

interface WeightedItem<T extends TreemapItem> {
  readonly item: T;
  readonly value: number;
  readonly order: number;
}

interface LayoutBounds {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

function compareKeys(left: string, right: string): number {
  if (left === right) {
    return 0;
  }

  return left < right ? -1 : 1;
}

/** Bruls et al. worst aspect ratio for a candidate row, safe against zeros. */
function worstAspectRatio(
  side: number,
  area: number,
  minArea: number,
  maxArea: number,
): number {
  if (!(side > 0) || !(area > 0) || !(minArea > 0) || !(maxArea > 0)) {
    return Number.POSITIVE_INFINITY;
  }

  const sideSquared = side * side;
  const high = (sideSquared * maxArea) / (area * area);
  const low = (area * area) / (sideSquared * minArea);

  return Math.max(high, low);
}

/**
 * Deterministic squarified treemap layout.
 *
 * Rects are emitted in descending value order (key ascending on ties). Items
 * with non-finite, zero or negative values are omitted, invalid container
 * sizes return an empty layout, and every rect stays inside the container.
 * No minimum pixel size is enforced: the caller decides which labels fit.
 */
export function layoutTreemap<T extends TreemapItem>(
  items: readonly T[],
  width: number,
  height: number,
): TreemapRect<T>[] {
  if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) {
    return [];
  }

  const weighted: WeightedItem<T>[] = [];
  items.forEach((item, order) => {
    if (!item || !Number.isFinite(item.value) || item.value <= 0) {
      return;
    }
    weighted.push({ item, value: item.value, order });
  });
  if (weighted.length === 0) {
    return [];
  }

  weighted.sort(
    (left, right) =>
      right.value - left.value ||
      compareKeys(left.item.key, right.item.key) ||
      left.order - right.order,
  );

  const total = weighted.reduce((sum, entry) => sum + entry.value, 0);
  if (!Number.isFinite(total) || total <= 0) {
    return [];
  }
  const totalArea = width * height;
  const scale = totalArea / total;
  if (!Number.isFinite(scale) || !(scale > 0)) {
    return [];
  }

  const rects: TreemapRect<T>[] = [];
  let bounds: LayoutBounds = { x: 0, y: 0, width, height };
  let index = 0;

  while (index < weighted.length) {
    const side = Math.min(bounds.width, bounds.height);
    if (!(side > 0)) {
      break;
    }

    const row: WeightedItem<T>[] = [];
    let rowArea = 0;
    let minArea = Number.POSITIVE_INFINITY;
    let maxArea = 0;
    let bestRatio = Number.POSITIVE_INFINITY;

    while (index < weighted.length) {
      const area = weighted[index].value * scale;
      if (!Number.isFinite(area) || !(area > 0)) {
        index += 1;
        continue;
      }
      const nextArea = rowArea + area;
      const nextMin = Math.min(minArea, area);
      const nextMax = Math.max(maxArea, area);
      const ratio =
        row.length === 0
          ? Number.POSITIVE_INFINITY
          : worstAspectRatio(side, nextArea, nextMin, nextMax);
      if (row.length > 0 && ratio > bestRatio) {
        break;
      }

      row.push(weighted[index]);
      rowArea = nextArea;
      minArea = nextMin;
      maxArea = nextMax;
      bestRatio = worstAspectRatio(side, rowArea, minArea, maxArea);
      index += 1;
    }
    if (row.length === 0) {
      break;
    }

    const lastRow = index >= weighted.length;
    const rightEdge = bounds.x + bounds.width;
    const bottomEdge = bounds.y + bounds.height;

    if (bounds.width >= bounds.height) {
      // Wide bounds: place a vertical column along the shorter (height) side.
      const rowWidth = lastRow ? bounds.width : rowArea / bounds.height;
      const unit = rowArea > 0 ? bounds.height / rowArea : 0;
      let y = bounds.y;
      row.forEach((entry, position) => {
        const area = entry.value * scale;
        let cellHeight = area * unit;
        if (position === row.length - 1) {
          cellHeight = bottomEdge - y;
        }
        cellHeight = Math.max(0, Math.min(cellHeight, bottomEdge - y));
        rects.push({
          item: entry.item,
          x: bounds.x,
          y,
          width: rowWidth,
          height: cellHeight,
          area,
        });
        y += cellHeight;
      });
      const nextX = bounds.x + rowWidth;
      bounds = {
        x: nextX,
        y: bounds.y,
        width: Math.max(0, rightEdge - nextX),
        height: bounds.height,
      };
    } else {
      // Tall bounds: place a horizontal row along the shorter (width) side.
      const rowHeight = lastRow ? bounds.height : rowArea / bounds.width;
      const unit = rowArea > 0 ? bounds.width / rowArea : 0;
      let x = bounds.x;
      row.forEach((entry, position) => {
        const area = entry.value * scale;
        let cellWidth = area * unit;
        if (position === row.length - 1) {
          cellWidth = rightEdge - x;
        }
        cellWidth = Math.max(0, Math.min(cellWidth, rightEdge - x));
        rects.push({
          item: entry.item,
          x,
          y: bounds.y,
          width: cellWidth,
          height: rowHeight,
          area,
        });
        x += cellWidth;
      });
      const nextY = bounds.y + rowHeight;
      bounds = {
        x: bounds.x,
        y: nextY,
        width: bounds.width,
        height: Math.max(0, bottomEdge - nextY),
      };
    }
  }

  return rects;
}
