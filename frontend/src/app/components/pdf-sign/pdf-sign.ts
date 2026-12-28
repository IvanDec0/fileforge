import { Component, inject, signal } from '@angular/core';
import {
  LucideFilePen as FilePen,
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
import { PDF_SIGN_COPY } from './pdf-sign-copy';

const PDF_SIGN_TOOL_ID = 'tool.pdf.sign';

/**
 * PDF signing page. The certificate password lives in a signal only: the page
 * opts out of remembered options and the last-request snapshot, and it clears
 * the password field once the run reaches a terminal state.
 */
@Component({
  selector: 'app-pdf-sign',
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
  templateUrl: './pdf-sign.html',
  styleUrls: ['./pdf-sign.css', '../pdf-page-ops/pdf-page-ops.css'],
})
export class PdfSign extends PdfPageOpsToolPage {
  readonly signIcon = FilePen;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly shieldIcon = ShieldCheck;

  readonly certificatePath = signal('');
  readonly privateKeyPath = signal('');
  readonly password = signal('');
  readonly reason = signal('');
  readonly location = signal('');
  readonly name = signal('');
  readonly contactInfo = signal('');
  readonly visible = signal(false);
  readonly page = signal(1);
  readonly x = signal(36);
  readonly y = signal(36);
  readonly width = signal(200);
  readonly height = signal(60);
  readonly fontSize = signal(9);

  private readonly fileDialog = inject(Wails);

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_SIGN_TOOL_ID,
      route: '/pdf-sign',
      copy: PDF_SIGN_COPY,
      verbPast: 'signed',
      toolLabel: 'PDF',
      optionsSchemaVersion: 1,
      rememberOptions: false,
    });
  }

  async chooseCertificate(): Promise<void> {
    const path = (await this.fileDialog.openFileDialog()).trim();
    if (!path) {
      return;
    }
    this.certificatePath.set(path);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  async choosePrivateKey(): Promise<void> {
    const path = (await this.fileDialog.openFileDialog()).trim();
    if (!path) {
      return;
    }
    this.privateKeyPath.set(path);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onCertificatePath(event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.certificatePath.set(value);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onPrivateKeyPath(event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.privateKeyPath.set(value);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onPassword(event: Event): void {
    this.password.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.actionMessage.set('');
  }

  onReason(event: Event): void {
    this.reason.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onLocation(event: Event): void {
    this.location.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onName(event: Event): void {
    this.name.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onContactInfo(event: Event): void {
    this.contactInfo.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onVisibleToggle(event: Event): void {
    this.visible.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onPageInput(event: Event): void {
    this.page.set(Math.trunc(this.readNumber(event, 1)));
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onXInput(event: Event): void {
    this.x.set(this.readNumber(event, 36));
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onYInput(event: Event): void {
    this.y.set(this.readNumber(event, 36));
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onWidthInput(event: Event): void {
    this.width.set(this.readNumber(event, 200));
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onHeightInput(event: Event): void {
    this.height.set(this.readNumber(event, 60));
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onFontSizeInput(event: Event): void {
    this.fontSize.set(this.readNumber(event, 9));
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  override async run(): Promise<void> {
    await super.run();
    // The request already copied the value; nothing keeps it in the page.
    this.password.set('');
  }

  override outputBadge(): string {
    return this.i18n.t(
      this.visible() ? 'pdfSign.badge.visible' : 'pdfSign.badge.invisible',
    );
  }

  protected override toolBlocked(): boolean {
    if (this.certificatePath().trim().length === 0) {
      return true;
    }
    if (!this.visible()) {
      return false;
    }
    return (
      this.page() < 1 ||
      this.width() <= 0 ||
      this.height() <= 0 ||
      this.fontSize() <= 0
    );
  }

  protected override extraHelper(): string {
    if (this.certificatePath().trim().length === 0) {
      return this.i18n.t('pdfSign.helper.certificate');
    }
    if (!this.visible()) {
      return '';
    }
    if (this.page() < 1) {
      return this.i18n.t('pdfSign.helper.page');
    }
    if (this.width() <= 0 || this.height() <= 0) {
      return this.i18n.t('pdfSign.helper.rect');
    }
    if (this.fontSize() <= 0) {
      return this.i18n.t('pdfSign.helper.fontSize');
    }
    return '';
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
    // Signing handles a password, so nothing is restored or remembered.
    this.certificatePath.set('');
    this.privateKeyPath.set('');
    this.password.set('');
    this.reason.set('');
    this.location.set('');
    this.name.set('');
    this.contactInfo.set('');
    this.visible.set(false);
    this.page.set(1);
    this.x.set(36);
    this.y.set(36);
    this.width.set(200);
    this.height.set(60);
    this.fontSize.set(9);
  }

  protected currentOptions(): Record<string, unknown> {
    return this.buildOptions();
  }

  protected buildOptions(): Record<string, unknown> {
    const options: Record<string, unknown> = {
      certificatePath: this.certificatePath().trim(),
      visible: this.visible(),
    };
    const keyPath = this.privateKeyPath().trim();
    if (keyPath.length > 0) {
      options['privateKeyPath'] = keyPath;
    }
    if (this.password().length > 0) {
      options['password'] = this.password();
    }
    const reason = this.reason().trim();
    if (reason.length > 0) {
      options['reason'] = reason;
    }
    const location = this.location().trim();
    if (location.length > 0) {
      options['location'] = location;
    }
    const name = this.name().trim();
    if (name.length > 0) {
      options['name'] = name;
    }
    const contactInfo = this.contactInfo().trim();
    if (contactInfo.length > 0) {
      options['contactInfo'] = contactInfo;
    }
    if (this.visible()) {
      options['page'] = this.page();
      options['x'] = this.x();
      options['y'] = this.y();
      options['width'] = this.width();
      options['height'] = this.height();
      options['fontSize'] = this.fontSize();
    }

    return options;
  }

  private readNumber(event: Event, fallback: number): number {
    const raw = (event.target as HTMLInputElement | null)?.value ?? '';
    if (raw.trim() === '') {
      return fallback;
    }
    const value = Number(raw);
    return Number.isFinite(value) ? value : fallback;
  }
}
