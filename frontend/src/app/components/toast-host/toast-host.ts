import { Component, inject, ChangeDetectionStrategy } from '@angular/core';
import {
  LucideAlertTriangle as AlertTriangle,
  LucideCheckCircle2 as CheckCircle2,
  LucideInfo as Info,
  type LucideIconInput,
  LucideDynamicIcon,
  LucideX as X,
  LucideXCircle as XCircle,
} from '@lucide/angular';

import { I18nService } from '../../services/i18n.service';
import { ToastService, type ToastItem } from '../../services/toast.service';

/**
 * Shell-level toast stack.
 *
 * Renders the ToastService queue bottom-right. Actions run their handler and
 * then dismiss the toast so the queue never keeps a stale call to action.
 */
@Component({
  selector: 'app-toast-host',
  standalone: true,
  imports: [LucideDynamicIcon],
  templateUrl: './toast-host.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './toast-host.css',
})
export class ToastHost {
  protected readonly toastService = inject(ToastService);
  readonly i18n = inject(I18nService);

  readonly closeIcon = X;

  readonly toneIcons: Record<ToastItem['tone'], LucideIconInput> = {
    success: CheckCircle2,
    warning: AlertTriangle,
    danger: XCircle,
    info: Info,
  };

  iconFor(tone: ToastItem['tone']): LucideIconInput {
    return this.toneIcons[tone] ?? Info;
  }

  runAction(toast: ToastItem): void {
    toast.action?.();
    this.toastService.dismiss(toast.id);
  }

  dismiss(id: number): void {
    this.toastService.dismiss(id);
  }
}
