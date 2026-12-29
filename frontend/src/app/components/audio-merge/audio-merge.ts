import { Component, computed, signal } from '@angular/core';
import {
  LucideFolderOpen as FolderOpen,
  LucideDynamicIcon,
  LucideShieldCheck as ShieldCheck,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { FileQueue, type FileQueueReorder } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard } from '../tool-flow/result-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { AUDIO_MERGE_COPY } from '../audio/audio-copy';
import { AudioToolPage, audioToolPageDeps } from '../audio/audio-tool-page';
import {
  AUDIO_INPUT_ACCEPT,
  AUDIO_INPUT_EXTENSIONS,
  DEFAULT_MERGE_MODE,
  MERGE_FADE_MAX,
  MERGE_MAX_INPUTS,
  MERGE_MODES,
  isMergeMode,
} from '../audio/audio-tool-config';
import type { MergeMode } from '../audio/audio-tool-config';

const AUDIO_MERGE_TOOL_ID = 'tool.audio.merge';

function parseFade(raw: string): number | null {
  const text = raw.trim();
  if (!text) {
    return null;
  }
  const value = Number(text);
  return Number.isFinite(value) && value >= 0 && value <= MERGE_FADE_MAX
    ? value
    : null;
}

/**
 * Multi-input audio merge.
 *
 * The queue order is preserved as the concat order and can be changed with
 * drag or the move buttons. Every input is decoded and the output is always
 * re-encoded into the first input's container (OGG becomes Opus, AAC becomes
 * M4A, and unsupported containers fall back to MP3).
 */
@Component({
  selector: 'app-audio-merge',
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
  templateUrl: './audio-merge.html',
  styleUrls: ['../audio/audio-tools.css', './audio-merge.css'],
})
export class AudioMerge extends AudioToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly modes = MERGE_MODES;
  readonly maxInputs = MERGE_MAX_INPUTS;
  readonly fadeMax = MERGE_FADE_MAX;

  readonly mode = signal<MergeMode>(DEFAULT_MERGE_MODE);
  readonly fadeInInput = signal('0');
  readonly fadeOutInput = signal('0');

  readonly fadeInValue = computed(() => parseFade(this.fadeInInput()));
  readonly fadeOutValue = computed(() => parseFade(this.fadeOutInput()));

  readonly fadeError = computed(() => {
    if (this.fadeInValue() !== null && this.fadeOutValue() !== null) {
      return '';
    }
    return this.i18n.t('audioMerge.fade.error', { max: MERGE_FADE_MAX });
  });

  constructor() {
    super(audioToolPageDeps(), {
      toolId: AUDIO_MERGE_TOOL_ID,
      route: '/audio-merge',
      copy: AUDIO_MERGE_COPY,
      verbPast: 'merged',
      acceptAttribute: AUDIO_INPUT_ACCEPT,
      acceptedExtensions: AUDIO_INPUT_EXTENSIONS,
      optionsSchemaVersion: 1,
    });
  }

  outputBadge(): string {
    return this.i18n.t('audioMerge.output.badge', {
      mode: this.modeLabel(this.mode()),
      count: this.selectedPaths().length,
    });
  }

  modeLabel(mode: MergeMode): string {
    return this.i18n.t(`audioMerge.mode.${mode}`);
  }

  override canRun(): boolean {
    return super.canRun() && this.selectedPaths().length >= 2;
  }

  override destinationLabel(): string {
    return (
      this.outputDir().trim() ||
      this.i18n.t('audioMerge.output.destinationFirst')
    );
  }

  moveUp(path: string): void {
    this.job.movePath(path, -1);
  }

  moveDown(path: string): void {
    this.job.movePath(path, 1);
  }

  onReorder(event: FileQueueReorder): void {
    this.job.reorderPath(event.path, event.to);
  }

  onModeChange(event: Event): void {
    const value = (event.target as HTMLSelectElement | null)?.value ?? '';
    if (!isMergeMode(value)) {
      return;
    }
    this.mode.set(value);
    this.scheduleFadePlan();
  }

  onFadeInInput(event: Event): void {
    this.fadeInInput.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.scheduleFadePlan();
  }

  onFadeOutInput(event: Event): void {
    this.fadeOutInput.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.scheduleFadePlan();
  }

  protected override canPlanPaths(): boolean {
    return this.selectedPaths().length >= 2;
  }

  protected override requestMode(_paths: string[]): 'single' | 'batch' {
    return 'single';
  }

  protected override toolBlocked(): boolean {
    return Boolean(this.fadeError());
  }

  protected override extraHelper(): string {
    const count = this.selectedPaths().length;
    if (count === 1) {
      return this.i18n.t('audioMerge.helper.addOneMore');
    }
    return this.fadeError();
  }

  protected defaultOptions(): Record<string, unknown> {
    return {
      mode: DEFAULT_MERGE_MODE,
      fadeInSeconds: 0,
      fadeOutSeconds: 0,
    };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    const result: Partial<Record<string, unknown>> = {};
    if (isMergeMode(stored['mode'])) {
      result['mode'] = stored['mode'];
    }
    for (const key of ['fadeInSeconds', 'fadeOutSeconds'] as const) {
      const value = stored[key];
      if (
        typeof value === 'number' &&
        Number.isFinite(value) &&
        value >= 0 &&
        value <= MERGE_FADE_MAX
      ) {
        result[key] = value;
      }
    }
    return result;
  }

  protected applyOptions(options: Record<string, unknown>): void {
    const restored = this.normalizeOptions(options);
    this.mode.set(
      isMergeMode(restored['mode']) ? restored['mode'] : DEFAULT_MERGE_MODE,
    );
    this.fadeInInput.set(
      String(
        typeof restored['fadeInSeconds'] === 'number'
          ? restored['fadeInSeconds']
          : 0,
      ),
    );
    this.fadeOutInput.set(
      String(
        typeof restored['fadeOutSeconds'] === 'number'
          ? restored['fadeOutSeconds']
          : 0,
      ),
    );
  }

  protected currentOptions(): Record<string, unknown> {
    return {
      mode: this.mode(),
      fadeInSeconds: this.fadeInValue() ?? 0,
      fadeOutSeconds: this.fadeOutValue() ?? 0,
    };
  }

  protected buildOptions(): Record<string, unknown> {
    return this.currentOptions();
  }

  private scheduleFadePlan(): void {
    if (this.selectedPaths().length < 2) {
      return;
    }
    if (this.toolBlocked()) {
      this.clearPlanForOptions();
      return;
    }
    this.refreshPlanForOptions();
  }
}
