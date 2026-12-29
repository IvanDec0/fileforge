import { Component, computed, effect, inject, input, signal } from '@angular/core';
import {
  LucideArrowLeft as ArrowLeft,
  LucideDynamicIcon,
  LucideFolderOpen as FolderOpen,
  LucideHouse as House,
} from '../../ui/icons';

import { I18nService } from '../../services/i18n.service';
import {
  DuplicateScanDiskUsage,
  DuplicateScanDiskUsageChildrenResponse,
  DuplicateScanDiskUsageNode,
  Wails,
} from '../../services/wails';
import { formatBytes } from '../../utils/format';
import { layoutTreemap, type TreemapItem, type TreemapRect } from '../../utils/treemap';

const TREEMAP_WIDTH = 1000;
const TREEMAP_HEIGHT = 560;
const VIEW_BOX = `0 0 ${TREEMAP_WIDTH} ${TREEMAP_HEIGHT}`;

interface TreemapView {
  path: string;
  name: string;
  kind: string;
  sizeBytes: number;
  fileCount: number;
  children: DuplicateScanDiskUsageNode[];
  childCount: number;
  truncated: boolean;
  otherBytes: number;
  otherFileCount: number;
  otherChildren: number;
}

interface TreemapDatum extends TreemapItem {
  node: DuplicateScanDiskUsageNode | null;
  label: string;
  directory: boolean;
  other: boolean;
  depth: number;
  family: string;
}

export interface TreemapCell extends TreemapRect<TreemapDatum> {
  key: string;
  tooltip: string;
  shortLabel: string;
  showLabel: boolean;
  directory: boolean;
  node: DuplicateScanDiskUsageNode | null;
  className: string;
}

const EXTENSION_FAMILIES: readonly {
  family: string;
  extensions: readonly string[];
}[] = [
  {
    family: 'image',
    extensions: [
      'jpg', 'jpeg', 'jpe', 'png', 'gif', 'webp', 'bmp', 'tif', 'tiff',
      'svg', 'avif', 'heic', 'heif', 'raw', 'cr2', 'nef',
    ],
  },
  {
    family: 'video',
    extensions: [
      'mp4', 'm4v', 'mov', 'mkv', 'webm', 'avi', 'wmv', 'flv', 'ts', 'mts',
      '3gp', 'ogv',
    ],
  },
  {
    family: 'audio',
    extensions: [
      'mp3', 'wav', 'flac', 'ogg', 'oga', 'opus', 'm4a', 'aac', 'wma',
      'aiff', 'aif',
    ],
  },
  {
    family: 'archive',
    extensions: [
      'zip', 'tar', 'gz', 'tgz', '7z', 'rar', 'bz2', 'xz', 'zst', 'iso',
      'dmg',
    ],
  },
  { family: 'pdf', extensions: ['pdf'] },
  {
    family: 'document',
    extensions: [
      'doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx', 'odt', 'ods', 'odp', 'rtf',
      'epub',
    ],
  },
  {
    family: 'code',
    extensions: [
      'js', 'ts', 'tsx', 'jsx', 'json', 'html', 'htm', 'css', 'go', 'py',
      'rs', 'java', 'c', 'cpp', 'h', 'sh', 'yml', 'yaml', 'xml', 'toml',
    ],
  },
  {
    family: 'text',
    extensions: ['txt', 'md', 'log', 'csv', 'srt', 'vtt'],
  },
];

/** Extension family that selects the file colour palette. */
export function treemapExtensionFamily(name: string): string {
  const index = name.lastIndexOf('.');
  if (index <= 0 || index === name.length - 1) {
    return 'other';
  }
  const extension = name.slice(index + 1).toLowerCase();
  for (const entry of EXTENSION_FAMILIES) {
    if (entry.extensions.includes(extension)) {
      return entry.family;
    }
  }

  return 'other';
}

/** Percentage of a parent folder, capped to 0..100 and trimmed for labels. */
export function treemapPercentLabel(value: number, total: number): string {
  if (!Number.isFinite(value) || !Number.isFinite(total) || value <= 0 || total <= 0) {
    return '0%';
  }
  const percent = Math.min(100, Math.max(0, (value / total) * 100));
  return percent >= 10 ? `${Math.round(percent)}%` : `${percent.toFixed(1)}%`;
}

function viewFromNode(node: DuplicateScanDiskUsageNode): TreemapView {
  const children = node.children ?? [];
  return {
    path: node.path,
    name: node.name,
    kind: node.kind,
    sizeBytes: node.sizeBytes,
    fileCount: node.fileCount,
    children,
    childCount: node.childCount ?? children.length,
    truncated: node.truncated ?? false,
    otherBytes: node.otherBytes ?? 0,
    otherFileCount: node.otherFileCount ?? 0,
    otherChildren: node.otherChildren ?? 0,
  };
}

function viewFromChildren(
  node: DuplicateScanDiskUsageNode,
  response: DuplicateScanDiskUsageChildrenResponse,
): TreemapView {
  const children = response.children ?? [];
  return {
    ...viewFromNode(node),
    children,
    childCount: response.childCount ?? node.childCount ?? children.length,
    truncated: response.truncated ?? false,
    otherBytes: response.otherBytes ?? 0,
    otherFileCount: response.otherFileCount ?? 0,
    otherChildren: response.otherChildren ?? 0,
  };
}

function truncateLabel(label: string, width: number): string {
  if (width < 48) {
    return '';
  }
  const maxChars = Math.floor((width - 12) / 6.4);
  if (maxChars < 4) {
    return '';
  }
  if (label.length <= maxChars) {
    return label;
  }

  return `${label.slice(0, Math.max(1, maxChars - 1))}…`;
}

/**
 * Read-only disk usage treemap with lazy drill-down.
 *
 * The parent passes the bounded root snapshot; clicking a folder calls
 * GetDiskUsageChildren and pushes the resulting view onto the local stack so
 * breadcrumbs and "up" navigation need no extra round-trips. Every rectangle
 * carries a `<title>` tooltip and the child list below is the accessible,
 * keyboard-friendly alternative.
 */
@Component({
  selector: 'app-duplicates-treemap',
  standalone: true,
  imports: [LucideDynamicIcon],
  templateUrl: './treemap.html',
  styleUrl: './treemap.css',
})
export class DuplicatesTreemap {
  readonly i18n = inject(I18nService);
  private readonly wails = inject(Wails);

  readonly scanId = input('');
  readonly diskUsage = input<DuplicateScanDiskUsage | null>(null);

  readonly upIcon = ArrowLeft;
  readonly rootIcon = House;
  readonly folderIcon = FolderOpen;
  readonly viewBox = VIEW_BOX;

  readonly loading = signal(false);
  readonly error = signal('');

  private readonly stack = signal<TreemapView[]>([]);
  private readonly stackKey = signal('');
  private lastScanKey = '';

  private readonly scanKey = computed(() => {
    const usage = this.diskUsage();
    if (!usage) {
      return '';
    }

    return `${this.scanId()}::${usage.root.path}::${usage.root.sizeBytes}::${usage.totalFiles}`;
  });

  private readonly rootView = computed<TreemapView | null>(() => {
    const usage = this.diskUsage();
    return usage ? viewFromNode(usage.root) : null;
  });

  readonly current = computed<TreemapView | null>(() => {
    const root = this.rootView();
    if (!root) {
      return null;
    }
    const views = this.stack();
    if (this.stackKey() === this.scanKey() && views.length > 0) {
      return views[views.length - 1] ?? root;
    }

    return root;
  });

  readonly trail = computed<{ path: string; name: string }[]>(() => {
    const root = this.rootView();
    if (!root) {
      return [];
    }
    const views =
      this.stackKey() === this.scanKey() && this.stack().length > 0
        ? this.stack()
        : [root];

    return views.map((view) => ({ path: view.path, name: view.name }));
  });

  readonly canGoUp = computed(() => this.trail().length > 1);

  readonly scanTotalSummary = computed(() => {
    const usage = this.diskUsage();
    if (!usage) {
      return '';
    }

    return `${formatBytes(usage.totalBytes)} · ${this.filesLabel(usage.totalFiles)}`;
  });

  readonly cells = computed<TreemapCell[]>(() => {
    const view = this.current();
    if (!view) {
      return [];
    }
    const depth = Math.max(0, this.effectiveStack().length - 1);
    const items: TreemapDatum[] = [];
    for (const child of view.children) {
      if (!(child.sizeBytes > 0)) {
        continue;
      }
      const directory = child.kind === 'directory';
      items.push({
        key: child.path,
        value: child.sizeBytes,
        node: child,
        label: child.name,
        directory,
        other: false,
        depth,
        family: directory ? 'dir' : treemapExtensionFamily(child.name),
      });
    }
    if (view.truncated && view.otherBytes > 0) {
      items.push({
        key: `${view.path}::other`,
        value: view.otherBytes,
        node: null,
        label: this.i18n.t('duplicates.treemap.otherLabel', {
          count: view.otherChildren,
        }),
        directory: false,
        other: true,
        depth,
        family: 'other-bucket',
      });
    }

    return layoutTreemap(items, TREEMAP_WIDTH, TREEMAP_HEIGHT).map((rect) => {
      const datum = rect.item;
      const size = formatBytes(datum.value);
      const percent = treemapPercentLabel(datum.value, view.sizeBytes);
      const tooltip = datum.other
        ? this.i18n.t('duplicates.treemap.otherTooltip', {
            count: view.otherChildren,
            size,
            percent,
          })
        : this.i18n.t('duplicates.treemap.tooltip', {
            name: datum.label,
            size,
            percent,
          });
      const shortLabel = truncateLabel(datum.label, rect.width);

      return {
        ...rect,
        key: datum.key,
        tooltip,
        shortLabel,
        showLabel: rect.height >= 22 && shortLabel.length > 0,
        directory: datum.directory,
        node: datum.node,
        className: this.cellClass(datum),
      };
    });
  });

  constructor() {
    effect(() => {
      const key = this.scanKey();
      if (key === this.lastScanKey) {
        return;
      }
      this.lastScanKey = key;
      this.stack.set([]);
      this.stackKey.set('');
      this.loading.set(false);
      this.error.set('');
    });
  }

  readonly formatBytes = formatBytes;

  filesLabel(count: number): string {
    return count === 1
      ? this.i18n.t('duplicates.group.filesOne', { count })
      : this.i18n.t('duplicates.group.filesMany', { count });
  }

  percentLabel(value: number, total: number): string {
    return treemapPercentLabel(value, total);
  }

  isDirectory(node: DuplicateScanDiskUsageNode): boolean {
    return node.kind === 'directory';
  }

  onCellClick(cell: TreemapCell): void {
    if (cell.directory && cell.node) {
      void this.drillInto(cell.node);
    }
  }

  onCellActivate(event: Event, cell: TreemapCell): void {
    if (!cell.directory || !cell.node) {
      return;
    }
    event.preventDefault();
    void this.drillInto(cell.node);
  }

  async drillInto(node: DuplicateScanDiskUsageNode): Promise<void> {
    if (node.kind !== 'directory' || this.loading()) {
      return;
    }
    const current = this.current();
    if (current && current.path === node.path) {
      return;
    }
    const scanId = this.scanId().trim();
    if (!scanId) {
      return;
    }

    this.loading.set(true);
    this.error.set('');
    try {
      const response = await this.wails.getDiskUsageChildren(scanId, node.path);
      if (this.scanId().trim() !== scanId) {
        return;
      }
      if (!response.success) {
        this.error.set(this.childrenError(response));
        return;
      }
      const views = this.effectiveStack();
      this.stackKey.set(this.scanKey());
      this.stack.set([...views, viewFromChildren(node, response)]);
    } catch {
      if (this.scanId().trim() === scanId) {
        this.error.set(this.i18n.t('duplicates.treemap.error.children'));
      }
    } finally {
      if (this.scanId().trim() === scanId) {
        this.loading.set(false);
      }
    }
  }

  goUp(): void {
    const views = this.effectiveStack();
    if (views.length <= 1) {
      return;
    }
    this.error.set('');
    this.stackKey.set(this.scanKey());
    this.stack.set(views.slice(0, -1));
  }

  goToRoot(): void {
    const views = this.effectiveStack();
    if (views.length === 0) {
      return;
    }
    this.error.set('');
    this.stackKey.set(this.scanKey());
    this.stack.set([views[0]]);
  }

  goToCrumb(index: number): void {
    const views = this.effectiveStack();
    if (index < 0 || index >= views.length - 1) {
      return;
    }
    this.error.set('');
    this.stackKey.set(this.scanKey());
    this.stack.set(views.slice(0, index + 1));
  }

  private effectiveStack(): TreemapView[] {
    const root = this.rootView();
    if (!root) {
      return [];
    }
    if (this.stackKey() === this.scanKey() && this.stack().length > 0) {
      return this.stack();
    }

    return [root];
  }

  private cellClass(datum: TreemapDatum): string {
    const classes = [
      'treemap-rect',
      `treemap-family-${datum.family}`,
    ];
    if (datum.directory) {
      classes.push('treemap-dir', `treemap-depth-${Math.min(4, datum.depth)}`);
    }
    if (datum.other) {
      classes.push('treemap-other');
    }

    return classes.join(' ');
  }

  private childrenError(
    response: DuplicateScanDiskUsageChildrenResponse,
  ): string {
    if (response.code === 'scan_not_found') {
      return this.i18n.t('duplicates.treemap.error.scanNotFound');
    }
    if (response.code === 'scan_not_ready') {
      return this.i18n.t('duplicates.treemap.error.scanNotReady');
    }
    if (response.code === 'invalid_path' || response.code === 'not_a_directory') {
      return this.i18n.t('duplicates.treemap.error.invalidPath');
    }

    return this.i18n.t('duplicates.treemap.error.children');
  }
}
