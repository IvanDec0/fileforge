import { Component, effect, signal } from '@angular/core';
import {
  LucideFolderOpen as FolderOpen,
  LucideDynamicIcon,
  LucideShieldCheck as ShieldCheck,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard } from '../tool-flow/result-card';
import type {
  ConformanceCheck,
  ConformanceFailedRule,
  ConformanceStatus,
  ConformanceSummary,
} from '../pdf-conformance/pdf-conformance';
import {
  PdfPageOpsToolPage,
  pdfPageOpsDeps,
} from '../pdf-page-ops/pdf-page-ops-tool-page';
import { PDF_PDFA_COPY } from './pdf-pdfa-copy';

const PDF_PDFA_TOOL_ID = 'tool.pdf.pdfa';

export type PdfaProfile = 'pdfa-1b' | 'pdfa-2b' | 'pdfa-3b';

export type PdfaMode = 'readiness' | 'authoritative';

export interface PdfaResult {
  inputPath: string;
  fileName: string;
  profile: PdfaProfile;
  mode: PdfaMode;
  authoritative: boolean;
  ready: boolean;
  summary: ConformanceSummary;
  checks: ConformanceCheck[];
  failedRules: ConformanceFailedRule[];
  warnings: string[];
}

type DetailsRecord = Record<string, unknown>;

/**
 * PDF/A converter page. FileForge rewrites the PDF with Ghostscript, validates
 * the produced file with the built-in conformance readiness checks, and runs
 * veraPDF authoritative validation when it is installed. A non-conformant
 * result is a failure, never a claimed PDF/A file.
 */
@Component({
  selector: 'app-pdf-pdfa',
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
  templateUrl: './pdf-pdfa.html',
  styleUrls: [
    './pdf-pdfa.css',
    '../pdf-conformance/pdf-conformance.css',
    '../pdf-page-ops/pdf-page-ops.css',
  ],
})
export class PdfPdfa extends PdfPageOpsToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly profiles: readonly PdfaProfile[] = [
    'pdfa-1b',
    'pdfa-2b',
    'pdfa-3b',
  ];

  readonly profile = signal<PdfaProfile>('pdfa-2b');
  readonly results = signal<PdfaResult[]>([]);

  private lastAdoptedJob = '';

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_PDFA_TOOL_ID,
      route: '/pdf-pdfa',
      copy: PDF_PDFA_COPY,
      verbPast: 'converted',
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

  profileLabel(profile: PdfaProfile): string {
    return this.i18n.t(`pdfPdfa.profile.${profile}`);
  }

  modeLabel(mode: PdfaMode): string {
    return this.i18n.t(`pdfPdfa.mode.${mode}`);
  }

  statusLabel(status: ConformanceStatus): string {
    return this.i18n.t(`pdfPdfa.status.${status}`);
  }

  resultMeta(result: PdfaResult): string {
    return this.i18n.t('pdfPdfa.results.meta', {
      profile: this.profileLabel(result.profile),
      mode: this.modeLabel(result.mode),
    });
  }

  verdictLabel(result: PdfaResult): string {
    return this.i18n.t(
      result.authoritative
        ? 'pdfPdfa.results.verdict.compliant'
        : 'pdfPdfa.results.verdict.ready',
    );
  }

  ruleContext(rule: ConformanceFailedRule): string {
    const context = rule.context?.trim() || rule.location?.trim() || '';
    return context
      ? this.i18n.t('pdfPdfa.results.ruleContext', { context })
      : '';
  }

  selectProfile(profile: PdfaProfile): void {
    if (this.profile() === profile) {
      return;
    }
    this.profile.set(profile);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  override outputBadge(): string {
    return this.profileLabel(this.profile());
  }

  protected defaultOptions(): Record<string, unknown> {
    return { profile: 'pdfa-2b' };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    const result: Partial<Record<string, unknown>> = {};
    if (this.isProfile(stored['profile'])) {
      result['profile'] = stored['profile'];
    }
    return result;
  }

  protected applyOptions(options: Record<string, unknown>): void {
    if (this.isProfile(options['profile'])) {
      this.profile.set(options['profile']);
    }
  }

  protected currentOptions(): Record<string, unknown> {
    return this.buildOptions();
  }

  protected buildOptions(): Record<string, unknown> {
    return { profile: this.profile() };
  }

  private adoptResults(job: {
    items?: Array<{
      success?: boolean;
      inputPath?: string;
      details?: DetailsRecord | null;
    }> | null;
  }): PdfaResult[] {
    const adopted: PdfaResult[] = [];
    for (const item of job.items ?? []) {
      if (!item.success || !item.details) {
        continue;
      }
      const details = item.details;
      const profile = this.toProfile(details['profile']);
      if (!profile) {
        continue;
      }
      const inputPath = item.inputPath ?? '';
      adopted.push({
        inputPath,
        fileName: inputPath.split(/[\\/]/).pop() ?? inputPath,
        profile,
        mode: details['authoritative'] === true ? 'authoritative' : 'readiness',
        authoritative: details['authoritative'] === true,
        ready: details['ready'] === true,
        summary: this.toSummary(details['summary']),
        checks: this.toChecks(details['checks']),
        failedRules: this.toFailedRules(details['failedRules']),
        warnings: this.toStringList(details['warnings']),
      });
    }
    return adopted;
  }

  private toChecks(raw: unknown): ConformanceCheck[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw
      .filter((entry): entry is DetailsRecord => this.isRecord(entry))
      .map((entry) => ({
        id: typeof entry['id'] === 'string' ? entry['id'] : '',
        label: typeof entry['label'] === 'string' ? entry['label'] : '',
        status: this.toStatus(entry['status']),
        reason: typeof entry['reason'] === 'string' ? entry['reason'] : '',
      }))
      .filter((entry) => entry.id !== '');
  }

  private toFailedRules(raw: unknown): ConformanceFailedRule[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw
      .filter((entry): entry is DetailsRecord => this.isRecord(entry))
      .map((entry) => ({
        ruleId: typeof entry['ruleId'] === 'string' ? entry['ruleId'] : '',
        description:
          typeof entry['description'] === 'string' ? entry['description'] : '',
        specification:
          typeof entry['specification'] === 'string'
            ? entry['specification']
            : undefined,
        clause: typeof entry['clause'] === 'string' ? entry['clause'] : undefined,
        testNumber:
          typeof entry['testNumber'] === 'number'
            ? entry['testNumber']
            : undefined,
        failedChecks:
          typeof entry['failedChecks'] === 'number'
            ? entry['failedChecks']
            : 0,
        location:
          typeof entry['location'] === 'string' ? entry['location'] : undefined,
        context:
          typeof entry['context'] === 'string' ? entry['context'] : undefined,
        errorMessage:
          typeof entry['errorMessage'] === 'string'
            ? entry['errorMessage']
            : undefined,
      }))
      .filter((entry) => entry.ruleId !== '');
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

  private toSummary(raw: unknown): ConformanceSummary {
    const summary: DetailsRecord = this.isRecord(raw) ? raw : {};
    return {
      pass: this.toCount(summary['pass']),
      fail: this.toCount(summary['fail']),
      warn: this.toCount(summary['warn']),
      unknown: this.toCount(summary['unknown']),
    };
  }

  private toStatus(raw: unknown): ConformanceStatus {
    return raw === 'pass' || raw === 'fail' || raw === 'warn' ? raw : 'unknown';
  }

  private toCount(raw: unknown): number {
    return typeof raw === 'number' && Number.isFinite(raw) && raw > 0
      ? Math.trunc(raw)
      : 0;
  }

  private toProfile(raw: unknown): PdfaProfile | null {
    return this.isProfile(raw) ? raw : null;
  }

  private isProfile(raw: unknown): raw is PdfaProfile {
    return raw === 'pdfa-1b' || raw === 'pdfa-2b' || raw === 'pdfa-3b';
  }

  private isRecord(raw: unknown): raw is DetailsRecord {
    return !!raw && typeof raw === 'object' && !Array.isArray(raw);
  }
}
