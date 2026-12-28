import { Component, effect, inject, signal } from '@angular/core';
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
import {
  PdfPageOpsToolPage,
  pdfPageOpsDeps,
} from '../pdf-page-ops/pdf-page-ops-tool-page';
import { Wails } from '../../services/wails';
import { PDF_VERIFY_SIGNATURE_COPY } from './pdf-verify-signature-copy';

const PDF_VERIFY_SIGNATURE_TOOL_ID = 'tool.pdf.verify_signature';

export interface VerifyWarning {
  code: string;
  message: string;
}

export interface VerifySignature {
  fieldName: string;
  page: number;
  filter: string;
  subFilter: string;
  name: string;
  reason: string;
  location: string;
  contactInfo: string;
  signingTime: string;
  hasSigningTime: boolean;
  digestAlgorithm: string;
  byteRange: number[];
  byteRangeValid: boolean;
  contentsRangeValid: boolean;
  coversWholeDocument: boolean;
  trailingChanges: number;
  contentsLength: number;
  cmsSize: number;
  signerSubject: string;
  signerIssuer: string;
  serialNumber: string;
  certNotBefore: string;
  certNotAfter: string;
  certValidAtSigningTime: boolean;
  chainTrusted: boolean;
  signatureValid: boolean;
  digestValid: boolean;
  signedAttributesValid: boolean;
  timestamped: boolean;
  revocationChecked: boolean;
  warnings: VerifyWarning[];
  error: string;
}

export interface VerifySignatureSummary {
  total: number;
  valid: number;
  invalid: number;
  trusted: number;
  withWarnings: number;
  withErrors: number;
}

export interface VerifySignatureResult {
  inputPath: string;
  fileName: string;
  reportPath: string;
  trustBundleUsed: boolean;
  signatureCount: number;
  allSignaturesValid: boolean;
  message: string;
  summary: VerifySignatureSummary;
  signatures: VerifySignature[];
}

export interface SignatureCheck {
  key: string;
  label: string;
  pass: boolean;
  text: string;
}

type DetailsRecord = Record<string, unknown>;

/**
 * PDF signature verification page. The engine inspects the PDF and returns
 * every signature plus its validity flags, coverage, chain trust and warnings
 * in the job details; this page renders that report and never re-reads the PDF.
 */
@Component({
  selector: 'app-pdf-verify-signature',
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
  templateUrl: './pdf-verify-signature.html',
  styleUrls: [
    './pdf-verify-signature.css',
    '../pdf-page-ops/pdf-page-ops.css',
  ],
})
export class PdfVerifySignature extends PdfPageOpsToolPage {
  readonly verifyIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly trustBundlePath = signal('');
  readonly results = signal<VerifySignatureResult[]>([]);

  private readonly fileDialog = inject(Wails);
  private lastAdoptedJob = '';

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_VERIFY_SIGNATURE_TOOL_ID,
      route: '/pdf-verify-signature',
      copy: PDF_VERIFY_SIGNATURE_COPY,
      verbPast: 'inspected',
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

  async chooseTrustBundle(): Promise<void> {
    const path = (await this.fileDialog.openFileDialog()).trim();
    if (!path) {
      return;
    }
    this.trustBundlePath.set(path);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  clearTrustBundle(): void {
    if (this.trustBundlePath() === '') {
      return;
    }
    this.trustBundlePath.set('');
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onTrustBundleInput(event: Event): void {
    this.trustBundlePath.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  override outputBadge(): string {
    return this.i18n.t('pdfVerifySignature.badge');
  }

  resultValid(result: VerifySignatureResult): boolean {
    return result.signatureCount > 0 && result.allSignaturesValid;
  }

  signatureValid(signature: VerifySignature): boolean {
    return (
      signature.error === '' &&
      signature.signatureValid &&
      signature.digestValid &&
      signature.signedAttributesValid
    );
  }

  signatureMeta(signature: VerifySignature): string {
    return this.i18n.t('pdfVerifySignature.signature.meta', {
      digest: signature.digestAlgorithm || '—',
      page: signature.page,
    });
  }

  trailingChangesLabel(count: number): string {
    return this.i18n.t('pdfVerifySignature.signature.trailingChanges', {
      count,
    });
  }

  signatureChecks(signature: VerifySignature): SignatureCheck[] {
    const flag = (pass: boolean): string =>
      this.i18n.t(
        pass
          ? 'pdfVerifySignature.flag.valid'
          : 'pdfVerifySignature.flag.invalid',
      );
    return [
      {
        key: 'signatureValid',
        label: this.i18n.t('pdfVerifySignature.check.signatureValid'),
        pass: signature.signatureValid,
        text: flag(signature.signatureValid),
      },
      {
        key: 'digestValid',
        label: this.i18n.t('pdfVerifySignature.check.digestValid'),
        pass: signature.digestValid,
        text: flag(signature.digestValid),
      },
      {
        key: 'signedAttributesValid',
        label: this.i18n.t('pdfVerifySignature.check.signedAttributesValid'),
        pass: signature.signedAttributesValid,
        text: flag(signature.signedAttributesValid),
      },
      {
        key: 'certValidAtSigningTime',
        label: this.i18n.t('pdfVerifySignature.check.certValidAtSigningTime'),
        pass: signature.certValidAtSigningTime,
        text: flag(signature.certValidAtSigningTime),
      },
      {
        key: 'chainTrusted',
        label: this.i18n.t('pdfVerifySignature.check.chainTrusted'),
        pass: signature.chainTrusted,
        text: this.i18n.t(
          signature.chainTrusted
            ? 'pdfVerifySignature.flag.trusted'
            : 'pdfVerifySignature.flag.untrusted',
        ),
      },
      {
        key: 'coversWholeDocument',
        label: this.i18n.t('pdfVerifySignature.check.coversWholeDocument'),
        pass: signature.coversWholeDocument,
        text: flag(signature.coversWholeDocument),
      },
    ];
  }

  protected defaultOptions(): Record<string, unknown> {
    return { trustBundlePath: '' };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    const result: Partial<Record<string, unknown>> = {};
    if (typeof stored['trustBundlePath'] === 'string') {
      result['trustBundlePath'] = stored['trustBundlePath'];
    }
    return result;
  }

  protected applyOptions(options: Record<string, unknown>): void {
    this.trustBundlePath.set(
      typeof options['trustBundlePath'] === 'string'
        ? options['trustBundlePath']
        : '',
    );
  }

  protected currentOptions(): Record<string, unknown> {
    return this.buildOptions();
  }

  protected buildOptions(): Record<string, unknown> {
    return { trustBundlePath: this.trustBundlePath().trim() };
  }

  private adoptResults(job: {
    items?: Array<{
      success?: boolean;
      inputPath?: string;
      outputPath?: string;
      details?: DetailsRecord | null;
    }> | null;
  }): VerifySignatureResult[] {
    const adopted: VerifySignatureResult[] = [];
    for (const item of job.items ?? []) {
      if (!item.success || !item.details) {
        continue;
      }
      const details = item.details;
      if (typeof details['signatureCount'] !== 'number') {
        continue;
      }
      const inputPath = item.inputPath ?? '';
      const fileFromDetails =
        typeof details['fileName'] === 'string' ? details['fileName'] : '';
      const reportPath =
        typeof details['reportPath'] === 'string'
          ? details['reportPath']
          : (item.outputPath ?? '');
      adopted.push({
        inputPath,
        fileName:
          fileFromDetails ||
          inputPath.split(/[\\/]/).pop() ||
          inputPath,
        reportPath,
        trustBundleUsed: details['trustBundleUsed'] === true,
        signatureCount: this.toCount(details['signatureCount']),
        allSignaturesValid: details['allSignaturesValid'] === true,
        message: this.toText(details['message']),
        summary: this.toSummary(details['summary']),
        signatures: this.toSignatures(details['signatures']),
      });
    }
    return adopted;
  }

  private toSummary(raw: unknown): VerifySignatureSummary {
    const summary: DetailsRecord = this.isRecord(raw) ? raw : {};
    return {
      total: this.toCount(summary['total']),
      valid: this.toCount(summary['valid']),
      invalid: this.toCount(summary['invalid']),
      trusted: this.toCount(summary['trusted']),
      withWarnings: this.toCount(summary['withWarnings']),
      withErrors: this.toCount(summary['withErrors']),
    };
  }

  private toSignatures(raw: unknown): VerifySignature[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw
      .filter((entry): entry is DetailsRecord => this.isRecord(entry))
      .map((entry) => ({
        fieldName: this.toText(entry['fieldName']),
        page: this.toCount(entry['page']),
        filter: this.toText(entry['filter']),
        subFilter: this.toText(entry['subFilter']),
        name: this.toText(entry['name']),
        reason: this.toText(entry['reason']),
        location: this.toText(entry['location']),
        contactInfo: this.toText(entry['contactInfo']),
        signingTime: this.toText(entry['signingTime']),
        hasSigningTime: entry['hasSigningTime'] === true,
        digestAlgorithm: this.toText(entry['digestAlgorithm']),
        byteRange: this.toNumbers(entry['byteRange']),
        byteRangeValid: entry['byteRangeValid'] === true,
        contentsRangeValid: entry['contentsRangeValid'] === true,
        coversWholeDocument: entry['coversWholeDocument'] === true,
        trailingChanges: this.toCount(entry['trailingChanges']),
        contentsLength: this.toCount(entry['contentsLength']),
        cmsSize: this.toCount(entry['cmsSize']),
        signerSubject: this.toText(entry['signerSubject']),
        signerIssuer: this.toText(entry['signerIssuer']),
        serialNumber: this.toText(entry['serialNumber']),
        certNotBefore: this.toText(entry['certNotBefore']),
        certNotAfter: this.toText(entry['certNotAfter']),
        certValidAtSigningTime: entry['certValidAtSigningTime'] === true,
        chainTrusted: entry['chainTrusted'] === true,
        signatureValid: entry['signatureValid'] === true,
        digestValid: entry['digestValid'] === true,
        signedAttributesValid: entry['signedAttributesValid'] === true,
        timestamped: entry['timestamped'] === true,
        revocationChecked: entry['revocationChecked'] === true,
        warnings: this.toWarnings(entry['warnings']),
        error: this.toText(entry['error']),
      }));
  }

  private toWarnings(raw: unknown): VerifyWarning[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw
      .filter((entry): entry is DetailsRecord => this.isRecord(entry))
      .map((entry) => ({
        code: this.toText(entry['code']),
        message: this.toText(entry['message']),
      }))
      .filter((entry) => entry.code !== '' || entry.message !== '');
  }

  private toNumbers(raw: unknown): number[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw
      .filter(
        (entry): entry is number =>
          typeof entry === 'number' && Number.isFinite(entry),
      )
      .map((entry) => Math.trunc(entry));
  }

  private toText(raw: unknown): string {
    return typeof raw === 'string' ? raw : '';
  }

  private toCount(raw: unknown): number {
    return typeof raw === 'number' && Number.isFinite(raw) && raw > 0
      ? Math.trunc(raw)
      : 0;
  }

  private isRecord(raw: unknown): raw is DetailsRecord {
    return !!raw && typeof raw === 'object' && !Array.isArray(raw);
  }
}
