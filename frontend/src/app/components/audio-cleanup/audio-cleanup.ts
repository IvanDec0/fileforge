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
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard } from '../tool-flow/result-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { AUDIO_CLEANUP_COPY } from '../audio/audio-copy';
import { AudioToolPage, audioToolPageDeps } from '../audio/audio-tool-page';
import {
  AUDIO_INPUT_ACCEPT,
  AUDIO_INPUT_EXTENSIONS,
  CLEANUP_HUM_FREQUENCIES,
  CLEANUP_PRESETS,
  CLEANUP_STRENGTH_MAX,
  CLEANUP_STRENGTH_MIN,
  DEFAULT_CLEANUP_PRESET,
  DEFAULT_CLEANUP_STRENGTH,
  isCleanupHumFrequency,
  isCleanupPreset,
} from '../audio/audio-tool-config';
import type { CleanupHumFrequency, CleanupPreset } from '../audio/audio-tool-config';

const AUDIO_CLEANUP_TOOL_ID = 'tool.audio.cleanup';

function parseStrength(raw: string): number | null {
  const text = raw.trim();
  if (!text) {
    return null;
  }
  const value = Number(text);
  if (
    !Number.isInteger(value) ||
    value < CLEANUP_STRENGTH_MIN ||
    value > CLEANUP_STRENGTH_MAX
  ) {
    return null;
  }
  return value;
}

/**
 * Noise and voice cleanup.
 *
 * Presets map to fixed documented ffmpeg chains; the custom preset exposes the
 * individual filters. The backend preserves the input container and never
 * overwrites the input.
 */
@Component({
  selector: 'app-audio-cleanup',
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
  templateUrl: './audio-cleanup.html',
  styleUrls: ['../audio/audio-tools.css', './audio-cleanup.css'],
})
export class AudioCleanup extends AudioToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly presets = CLEANUP_PRESETS;
  readonly humFrequencies = CLEANUP_HUM_FREQUENCIES;
  readonly strengthMin = CLEANUP_STRENGTH_MIN;
  readonly strengthMax = CLEANUP_STRENGTH_MAX;

  readonly preset = signal<CleanupPreset>(DEFAULT_CLEANUP_PRESET);
  readonly denoise = signal(true);
  readonly strengthInput = signal(String(DEFAULT_CLEANUP_STRENGTH));
  readonly humFrequency = signal<CleanupHumFrequency>('off');
  readonly noiseGate = signal(false);
  readonly declick = signal(false);

  readonly strengthValue = computed(() => parseStrength(this.strengthInput()));
  readonly isCustom = computed(() => this.preset() === 'custom');

  readonly strengthError = computed(() => {
    if (!this.isCustom() || !this.denoise()) {
      return '';
    }
    if (this.strengthValue() !== null) {
      return '';
    }
    return this.i18n.t('audioCleanup.strength.error', {
      min: CLEANUP_STRENGTH_MIN,
      max: CLEANUP_STRENGTH_MAX,
    });
  });

  readonly customEmpty = computed(
    () =>
      this.isCustom() &&
      !this.denoise() &&
      this.humFrequency() === 'off' &&
      !this.noiseGate() &&
      !this.declick(),
  );

  readonly customError = computed(() =>
    this.customEmpty() ? this.i18n.t('audioCleanup.custom.empty') : '',
  );

  constructor() {
    super(audioToolPageDeps(), {
      toolId: AUDIO_CLEANUP_TOOL_ID,
      route: '/audio-cleanup',
      copy: AUDIO_CLEANUP_COPY,
      verbPast: 'cleaned',
      acceptAttribute: AUDIO_INPUT_ACCEPT,
      acceptedExtensions: AUDIO_INPUT_EXTENSIONS,
      optionsSchemaVersion: 1,
    });
  }

  outputBadge(): string {
    return this.presetLabel(this.preset());
  }

  presetLabel(preset: CleanupPreset): string {
    return this.i18n.t(`audioCleanup.preset.${preset}`);
  }

  humLabel(value: CleanupHumFrequency): string {
    return this.i18n.t(`audioCleanup.hum.${value}`);
  }

  selectPreset(preset: CleanupPreset): void {
    if (!isCleanupPreset(preset) || preset === this.preset()) {
      return;
    }
    this.preset.set(preset);
    this.refreshPlanForOptions();
  }

  onDenoiseToggle(event: Event): void {
    this.denoise.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.scheduleCustomPlan();
  }

  onStrengthInput(event: Event): void {
    this.strengthInput.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.scheduleCustomPlan();
  }

  onHumChange(event: Event): void {
    const value = (event.target as HTMLSelectElement | null)?.value ?? '';
    if (!isCleanupHumFrequency(value)) {
      return;
    }
    this.humFrequency.set(value);
    this.scheduleCustomPlan();
  }

  onNoiseGateToggle(event: Event): void {
    this.noiseGate.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.scheduleCustomPlan();
  }

  onDeclickToggle(event: Event): void {
    this.declick.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.scheduleCustomPlan();
  }

  protected override toolBlocked(): boolean {
    return Boolean(
      this.strengthError() || this.customError(),
    );
  }

  protected defaultOptions(): Record<string, unknown> {
    return {
      preset: DEFAULT_CLEANUP_PRESET,
      denoise: true,
      denoiseStrength: DEFAULT_CLEANUP_STRENGTH,
      humFrequency: 'off',
      noiseGate: false,
      declick: false,
    };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    const result: Partial<Record<string, unknown>> = {};
    if (isCleanupPreset(stored['preset'])) {
      result['preset'] = stored['preset'];
    }
    if (typeof stored['denoise'] === 'boolean') {
      result['denoise'] = stored['denoise'];
    }
    const strength = stored['denoiseStrength'];
    if (
      typeof strength === 'number' &&
      Number.isInteger(strength) &&
      strength >= CLEANUP_STRENGTH_MIN &&
      strength <= CLEANUP_STRENGTH_MAX
    ) {
      result['denoiseStrength'] = strength;
    }
    if (isCleanupHumFrequency(stored['humFrequency'])) {
      result['humFrequency'] = stored['humFrequency'];
    }
    if (typeof stored['noiseGate'] === 'boolean') {
      result['noiseGate'] = stored['noiseGate'];
    }
    if (typeof stored['declick'] === 'boolean') {
      result['declick'] = stored['declick'];
    }
    return result;
  }

  protected applyOptions(options: Record<string, unknown>): void {
    const restored = this.normalizeOptions(options);
    this.preset.set(
      isCleanupPreset(restored['preset'])
        ? restored['preset']
        : DEFAULT_CLEANUP_PRESET,
    );
    this.denoise.set(
      typeof restored['denoise'] === 'boolean' ? restored['denoise'] : true,
    );
    this.strengthInput.set(
      String(
        typeof restored['denoiseStrength'] === 'number'
          ? restored['denoiseStrength']
          : DEFAULT_CLEANUP_STRENGTH,
      ),
    );
    this.humFrequency.set(
      isCleanupHumFrequency(restored['humFrequency'])
        ? restored['humFrequency']
        : 'off',
    );
    this.noiseGate.set(
      typeof restored['noiseGate'] === 'boolean'
        ? restored['noiseGate']
        : false,
    );
    this.declick.set(
      typeof restored['declick'] === 'boolean' ? restored['declick'] : false,
    );
  }

  protected currentOptions(): Record<string, unknown> {
    return {
      preset: this.preset(),
      denoise: this.denoise(),
      denoiseStrength: this.strengthValue() ?? DEFAULT_CLEANUP_STRENGTH,
      humFrequency: this.humFrequency(),
      noiseGate: this.noiseGate(),
      declick: this.declick(),
    };
  }

  protected buildOptions(): Record<string, unknown> {
    if (!this.isCustom()) {
      return { preset: this.preset() };
    }
    const options: Record<string, unknown> = {
      preset: 'custom',
      denoise: this.denoise(),
      humFrequency: this.humFrequency(),
      noiseGate: this.noiseGate(),
      declick: this.declick(),
    };
    if (this.denoise()) {
      options['denoiseStrength'] =
        this.strengthValue() ?? DEFAULT_CLEANUP_STRENGTH;
    }
    return options;
  }

  private scheduleCustomPlan(): void {
    if (this.toolBlocked()) {
      this.clearPlanForOptions();
      return;
    }
    this.refreshPlanForOptions();
  }
}
