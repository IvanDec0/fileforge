import { Component, computed, signal, WritableSignal } from '@angular/core';
import {
  LucideFolderOpen as FolderOpen,
  LucideDynamicIcon,
  LucideShieldCheck as ShieldCheck,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard } from '../tool-flow/result-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { AUDIO_TRIM_SILENCE_COPY } from '../audio/audio-copy';
import { AudioToolPage, audioToolPageDeps } from '../audio/audio-tool-page';
import {
  AUDIO_INPUT_ACCEPT,
  AUDIO_INPUT_EXTENSIONS,
  TRIM_MIN_SILENCE_DEFAULT,
  TRIM_MIN_SILENCE_MAX,
  TRIM_MIN_SILENCE_MIN,
  TRIM_PADDING_DEFAULT,
  TRIM_PADDING_MAX,
  TRIM_PADDING_MIN,
  TRIM_THRESHOLD_DEFAULT,
  TRIM_THRESHOLD_MAX,
  TRIM_THRESHOLD_MIN,
} from '../audio/audio-tool-config';

const AUDIO_TRIM_SILENCE_TOOL_ID = 'tool.audio.trim_silence';

function parseInRange(raw: string, min: number, max: number): number | null {
  const text = raw.trim();
  if (!text) {
    return null;
  }
  const value = Number(text);
  return Number.isFinite(value) && value >= min && value <= max ? value : null;
}

/**
 * Silence trimmer.
 *
 * The backend detects silences once during planning and stores the exact kept
 * segments in the plan; the page only edits the threshold, minimum silence and
 * padding. A file with no removable silence is still exported with a
 * `no_silence_removed` warning instead of failing silently.
 */
@Component({
  selector: 'app-audio-trim-silence',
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
  templateUrl: './audio-trim-silence.html',
  styleUrls: ['../audio/audio-tools.css'],
})
export class AudioTrimSilence extends AudioToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly thresholdMin = TRIM_THRESHOLD_MIN;
  readonly thresholdMax = TRIM_THRESHOLD_MAX;
  readonly minSilenceMin = TRIM_MIN_SILENCE_MIN;
  readonly minSilenceMax = TRIM_MIN_SILENCE_MAX;
  readonly paddingMin = TRIM_PADDING_MIN;
  readonly paddingMax = TRIM_PADDING_MAX;

  readonly thresholdInput = signal(String(TRIM_THRESHOLD_DEFAULT));
  readonly minSilenceInput = signal(String(TRIM_MIN_SILENCE_DEFAULT));
  readonly paddingInput = signal(String(TRIM_PADDING_DEFAULT));

  readonly thresholdValue = computed(() =>
    parseInRange(this.thresholdInput(), TRIM_THRESHOLD_MIN, TRIM_THRESHOLD_MAX),
  );
  readonly minSilenceValue = computed(() =>
    parseInRange(
      this.minSilenceInput(),
      TRIM_MIN_SILENCE_MIN,
      TRIM_MIN_SILENCE_MAX,
    ),
  );
  readonly paddingValue = computed(() =>
    parseInRange(this.paddingInput(), TRIM_PADDING_MIN, TRIM_PADDING_MAX),
  );

  readonly optionError = computed(() => {
    if (
      this.thresholdValue() === null ||
      this.minSilenceValue() === null ||
      this.paddingValue() === null
    ) {
      return this.i18n.t('audioTrimSilence.option.error');
    }
    return '';
  });

  constructor() {
    super(audioToolPageDeps(), {
      toolId: AUDIO_TRIM_SILENCE_TOOL_ID,
      route: '/audio-trim-silence',
      copy: AUDIO_TRIM_SILENCE_COPY,
      verbPast: 'trimmed',
      acceptAttribute: AUDIO_INPUT_ACCEPT,
      acceptedExtensions: AUDIO_INPUT_EXTENSIONS,
      optionsSchemaVersion: 1,
    });
  }

  outputBadge(): string {
    return this.i18n.t('audioTrimSilence.output.summary', {
      threshold: this.thresholdValue() ?? TRIM_THRESHOLD_DEFAULT,
      minSilence: this.minSilenceValue() ?? TRIM_MIN_SILENCE_DEFAULT,
      padding: this.paddingValue() ?? TRIM_PADDING_DEFAULT,
    });
  }

  onThresholdInput(event: Event): void {
    this.updateNumber(this.thresholdInput, event);
  }

  onMinSilenceInput(event: Event): void {
    this.updateNumber(this.minSilenceInput, event);
  }

  onPaddingInput(event: Event): void {
    this.updateNumber(this.paddingInput, event);
  }

  protected override toolBlocked(): boolean {
    return Boolean(this.optionError());
  }

  protected defaultOptions(): Record<string, unknown> {
    return {
      thresholdDb: TRIM_THRESHOLD_DEFAULT,
      minSilenceSeconds: TRIM_MIN_SILENCE_DEFAULT,
      paddingSeconds: TRIM_PADDING_DEFAULT,
    };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    const result: Partial<Record<string, unknown>> = {};
    const threshold = stored['thresholdDb'];
    if (
      typeof threshold === 'number' &&
      threshold >= TRIM_THRESHOLD_MIN &&
      threshold <= TRIM_THRESHOLD_MAX
    ) {
      result['thresholdDb'] = threshold;
    }
    const minSilence = stored['minSilenceSeconds'];
    if (
      typeof minSilence === 'number' &&
      minSilence >= TRIM_MIN_SILENCE_MIN &&
      minSilence <= TRIM_MIN_SILENCE_MAX
    ) {
      result['minSilenceSeconds'] = minSilence;
    }
    const padding = stored['paddingSeconds'];
    if (
      typeof padding === 'number' &&
      padding >= TRIM_PADDING_MIN &&
      padding <= TRIM_PADDING_MAX
    ) {
      result['paddingSeconds'] = padding;
    }
    return result;
  }

  protected applyOptions(options: Record<string, unknown>): void {
    const restored = this.normalizeOptions(options);
    this.thresholdInput.set(
      String(restored['thresholdDb'] ?? TRIM_THRESHOLD_DEFAULT),
    );
    this.minSilenceInput.set(
      String(restored['minSilenceSeconds'] ?? TRIM_MIN_SILENCE_DEFAULT),
    );
    this.paddingInput.set(
      String(restored['paddingSeconds'] ?? TRIM_PADDING_DEFAULT),
    );
  }

  protected currentOptions(): Record<string, unknown> {
    return {
      thresholdDb: this.thresholdValue() ?? TRIM_THRESHOLD_DEFAULT,
      minSilenceSeconds: this.minSilenceValue() ?? TRIM_MIN_SILENCE_DEFAULT,
      paddingSeconds: this.paddingValue() ?? TRIM_PADDING_DEFAULT,
    };
  }

  protected buildOptions(): Record<string, unknown> {
    return this.currentOptions();
  }

  private updateNumber(
    target: WritableSignal<string>,
    event: Event,
  ): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    target.set(value);
    if (this.toolBlocked()) {
      this.clearPlanForOptions();
      return;
    }
    this.refreshPlanForOptions();
  }
}
