import { describe, expect, it } from 'vitest';
import { Component, ChangeDetectionStrategy } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  LucideActivity as ActivityIcon,
  LucideDynamicIcon,
} from './ui/icons';
import { detectChanges, whenStable } from '../testing/fixture';

@Component({
  standalone: true,
  imports: [LucideDynamicIcon],
  changeDetection: ChangeDetectionStrategy.Eager,
  template: `
    <svg
      class="home-search-icon"
      [lucideIcon]="icon"
      [size]="18"
      [strokeWidth]="1.75"
      aria-hidden="true"
    ></svg>
  `,
})
class IconHost {
  readonly icon = ActivityIcon;
}

describe('Lucide icons', () => {
  it('renders the dynamic icon with class, size, stroke width and glyph', async () => {
    await TestBed.configureTestingModule({
      imports: [IconHost],
    }).compileComponents();
    const fixture = TestBed.createComponent(IconHost);
    detectChanges(fixture);
    await whenStable(fixture);

    const svg = fixture.nativeElement.querySelector('svg') as SVGSVGElement;
    expect(svg).toBeTruthy();
    expect(svg.getAttribute('width')).toBe('18');
    expect(svg.getAttribute('height')).toBe('18');
    expect(svg.getAttribute('stroke-width')).toBe('1.75');
    expect(svg.getAttribute('aria-hidden')).toBe('true');
    expect(svg.classList.contains('lucide')).toBe(true);
    expect(svg.classList.contains('lucide-activity')).toBe(true);
    expect(svg.classList.contains('home-search-icon')).toBe(true);
    const shapes = svg.querySelectorAll(
      'path, circle, line, polyline, rect, ellipse',
    );
    expect(shapes).toHaveLength(ActivityIcon.node.length);
    expect(shapes[0].getAttribute('d')).toBe(
      ActivityIcon.node[0][1]['d'],
    );
  });
});
