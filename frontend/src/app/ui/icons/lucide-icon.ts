import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
} from '@angular/core';
import type { LucideIconInput } from './types';

@Component({
  selector: 'svg[lucideIcon]',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    xmlns: 'http://www.w3.org/2000/svg',
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    'stroke-linecap': 'round',
    'stroke-linejoin': 'round',
    '[attr.width]': 'size()',
    '[attr.height]': 'size()',
    '[attr.stroke-width]': 'strokeWidth()',
    '[attr.aria-hidden]': 'ariaHidden() ?? true',
    '[class]': 'hostClass()',
  },
  template: `
    @for (node of lucideIcon().node; track $index) {
      @let attrs = node[1];
      @switch (node[0]) {
        @case ('path') {
          <svg:path
            [attr.class]="attrs['class']"
            [attr.d]="attrs['d']"
            [attr.id]="attrs['id']"
            [attr.opacity]="attrs['opacity']"
            [attr.stroke]="attrs['stroke']"
            [attr.stroke-opacity]="attrs['stroke-opacity']"
            [attr.fill]="attrs['fill']"
            [attr.fill-opacity]="attrs['fill-opacity']"
            [attr.vector-effect]="attrs['vector-effect']"
          />
        }
        @case ('rect') {
          <svg:rect
            [attr.class]="attrs['class']"
            [attr.id]="attrs['id']"
            [attr.x]="attrs['x']"
            [attr.y]="attrs['y']"
            [attr.width]="attrs['width']"
            [attr.height]="attrs['height']"
            [attr.rx]="attrs['rx']"
            [attr.ry]="attrs['ry']"
            [attr.opacity]="attrs['opacity']"
            [attr.stroke]="attrs['stroke']"
            [attr.stroke-opacity]="attrs['stroke-opacity']"
            [attr.fill]="attrs['fill']"
            [attr.fill-opacity]="attrs['fill-opacity']"
            [attr.vector-effect]="attrs['vector-effect']"
          />
        }
        @case ('circle') {
          <svg:circle
            [attr.class]="attrs['class']"
            [attr.id]="attrs['id']"
            [attr.cx]="attrs['cx']"
            [attr.cy]="attrs['cy']"
            [attr.r]="attrs['r']"
            [attr.opacity]="attrs['opacity']"
            [attr.stroke]="attrs['stroke']"
            [attr.stroke-opacity]="attrs['stroke-opacity']"
            [attr.fill]="attrs['fill']"
            [attr.fill-opacity]="attrs['fill-opacity']"
            [attr.vector-effect]="attrs['vector-effect']"
          />
        }
        @case ('line') {
          <svg:line
            [attr.class]="attrs['class']"
            [attr.id]="attrs['id']"
            [attr.x1]="attrs['x1']"
            [attr.x2]="attrs['x2']"
            [attr.y1]="attrs['y1']"
            [attr.y2]="attrs['y2']"
            [attr.opacity]="attrs['opacity']"
            [attr.stroke]="attrs['stroke']"
            [attr.stroke-opacity]="attrs['stroke-opacity']"
            [attr.fill]="attrs['fill']"
            [attr.fill-opacity]="attrs['fill-opacity']"
            [attr.vector-effect]="attrs['vector-effect']"
          />
        }
        @case ('ellipse') {
          <svg:ellipse
            [attr.class]="attrs['class']"
            [attr.id]="attrs['id']"
            [attr.cx]="attrs['cx']"
            [attr.cy]="attrs['cy']"
            [attr.rx]="attrs['rx']"
            [attr.ry]="attrs['ry']"
            [attr.opacity]="attrs['opacity']"
            [attr.stroke]="attrs['stroke']"
            [attr.stroke-opacity]="attrs['stroke-opacity']"
            [attr.fill]="attrs['fill']"
            [attr.fill-opacity]="attrs['fill-opacity']"
            [attr.vector-effect]="attrs['vector-effect']"
          />
        }
        @case ('polyline') {
          <svg:polyline
            [attr.class]="attrs['class']"
            [attr.id]="attrs['id']"
            [attr.points]="attrs['points']"
            [attr.opacity]="attrs['opacity']"
            [attr.stroke]="attrs['stroke']"
            [attr.stroke-opacity]="attrs['stroke-opacity']"
            [attr.fill]="attrs['fill']"
            [attr.fill-opacity]="attrs['fill-opacity']"
            [attr.vector-effect]="attrs['vector-effect']"
          />
        }
        @case ('polygon') {
          <svg:polygon
            [attr.class]="attrs['class']"
            [attr.id]="attrs['id']"
            [attr.points]="attrs['points']"
            [attr.opacity]="attrs['opacity']"
            [attr.stroke]="attrs['stroke']"
            [attr.stroke-opacity]="attrs['stroke-opacity']"
            [attr.fill]="attrs['fill']"
            [attr.fill-opacity]="attrs['fill-opacity']"
            [attr.vector-effect]="attrs['vector-effect']"
          />
        }
      }
    }
  `,
})
export class LucideDynamicIcon {
  readonly lucideIcon = input.required<LucideIconInput>();
  readonly size = input<number | string>(24);
  readonly strokeWidth = input<number | string>(2);
  readonly ariaHidden = input<string | boolean | undefined>(undefined, {
    alias: 'aria-hidden',
  });

  protected readonly hostClass = computed(
    () => `lucide lucide-${this.lucideIcon().name}`,
  );
}
