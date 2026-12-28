import { Component, effect, signal } from '@angular/core';
import {
  LucideFolderOpen as FolderOpen,
  LucideDynamicIcon,
  LucideTriangleAlert as TriangleAlert,
  LucideWrench as Wrench,
  LucideX as X,
} from '../../ui/icons';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard } from '../tool-flow/result-card';
import {
  PdfPageOpsToolPage,
  pdfPageOpsDeps,
} from '../pdf-page-ops/pdf-page-ops-tool-page';
import { PDF_REPAIR_COPY } from './pdf-repair-copy';

const PDF_REPAIR_TOOL_ID = 'tool.pdf.repair';

export type RepairStrategy = 'copy' | 'native' | 'ghostscript';

export interface RepairWarning {
  code: string;
  message: string;
}

export interface RepairResult {
  inputPath: string;
  fileName: string;
  strategy: RepairStrategy;
  repaired: boolean;
  fallbackUsed: boolean;
  pageCount: number;
  objectsRecovered: number;
  objectsSkipped: number;
  compressedObjects: number;
  streamLengthsFixed: number;
  pagesRecovered: number;
  warnings: string[];
  repairWarnings: RepairWarning[];
  libraryError: string;
}

type DetailsRecord = Record<string, unknown>;

/**
 * PDF repair page. Clean files are copied unchanged, damaged files are
 * recovered with the hardened go-pdfgen repair parser, and Ghostscript is an
 * optional rewrite fallback. The input is never modified.
 */
@Component({
  selector: 'app-pdf-repair',
  standalone: true,
  imports: [
    LucideDynamicIcon,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    OutputPlanCard,
    ResultCard,
    JobCard,
  ],
  templateUrl: './pdf-repair.html',
  styleUrls: ['./pdf-repair.css', '../pdf-page-ops/pdf-page-ops.css'],
})
export class PdfRepair extends PdfPageOpsToolPage {
  readonly wrenchIcon = Wrench;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly results = signal<RepairResult[]>([]);

  private lastAdoptedJob = '';

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_REPAIR_TOOL_ID,
      route: '/pdf-repair',
      copy: PDF_REPAIR_COPY,
      verbPast: 'repaired',
      toolLabel: 'PDF',
      optionsSchemaVersion: 1,
    });

    effect(() => {
      const job = this.terminalJob();
      if (!job) {
        this.lastAdoptedJob = '';
        this.results.set([]);
        return;
      }
      if (job.jobId === this.lastAdoptedJob) {
        return;
      }
      this.lastAdoptedJob = job.jobId;
      this.results.set(this.adoptResults(job));
    });
  }

  strategyLabel(strategy: RepairStrategy): string {
    return this.i18n.t(`pdfRepair.strategy.${strategy}`);
  }

  resultMeta(result: RepairResult): string {
    return this.i18n.t('pdfRepair.results.pages', {
      count: result.pageCount,
    });
  }

  override outputBadge(): string {
    return this.i18n.t('pdfRepair.badge');
  }

  protected defaultOptions(): Record<string, unknown> {
    return {};
  }

  protected normalizeOptions(
    _stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    return {};
  }

  protected applyOptions(_options: Record<string, unknown>): void {
    // Repair has no configurable options; only the destination is remembered
    // through the shared run controller.
  }

  protected currentOptions(): Record<string, unknown> {
    return this.buildOptions();
  }

  protected buildOptions(): Record<string, unknown> {
    return {};
  }

  private adoptResults(job: {
    items?: Array<{
      success?: boolean;
      inputPath?: string;
      details?: DetailsRecord | null;
    }> | null;
  }): RepairResult[] {
    const adopted: RepairResult[] = [];
    for (const item of job.items ?? []) {
      if (!item.success || !item.details) {
        continue;
      }
      const details = item.details;
      const strategy = this.toStrategy(details['strategy']);
      if (!strategy) {
        continue;
      }
      const inputPath = item.inputPath ?? '';
      adopted.push({
        inputPath,
        fileName: inputPath.split(/[\\/]/).pop() ?? inputPath,
        strategy,
        repaired: details['repaired'] === true,
        fallbackUsed: details['fallbackUsed'] === true,
        pageCount: this.toCount(details['pageCount']),
        objectsRecovered: this.toCount(details['objectsRecovered']),
        objectsSkipped: this.toCount(details['objectsSkipped']),
        compressedObjects: this.toCount(details['compressedObjects']),
        streamLengthsFixed: this.toCount(details['streamLengthsFixed']),
        pagesRecovered: this.toCount(details['pagesRecovered']),
        warnings: this.toStringList(details['warnings']),
        repairWarnings: this.toRepairWarnings(details['repairWarnings']),
        libraryError:
          typeof details['libraryError'] === 'string'
            ? details['libraryError']
            : '',
      });
    }
    return adopted;
  }

  private toRepairWarnings(raw: unknown): RepairWarning[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw
      .filter((entry): entry is DetailsRecord => this.isRecord(entry))
      .map((entry) => ({
        code: typeof entry['code'] === 'string' ? entry['code'] : '',
        message: typeof entry['message'] === 'string' ? entry['message'] : '',
      }))
      .filter((entry) => entry.code !== '' || entry.message !== '');
  }

  private toStringList(raw: unknown): string[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw.filter(
      (entry): entry is string =>
        typeof entry === 'string' && entry.trim().length > 0,
    );
  }

  private toCount(raw: unknown): number {
    return typeof raw === 'number' && Number.isFinite(raw) && raw > 0
      ? Math.trunc(raw)
      : 0;
  }

  private toStrategy(raw: unknown): RepairStrategy | null {
    return raw === 'copy' || raw === 'native' || raw === 'ghostscript'
      ? raw
      : null;
  }

  private isRecord(raw: unknown): raw is DetailsRecord {
    return !!raw && typeof raw === 'object' && !Array.isArray(raw);
  }
}
