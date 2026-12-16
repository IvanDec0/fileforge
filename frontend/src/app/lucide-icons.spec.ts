import { Component, ChangeDetectionStrategy } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { LucideActivity as ActivityIcon, LucideDynamicIcon } from '@lucide/angular';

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
    await TestBed.configureTestingModule({ imports: [IconHost] }).compileComponents();
    const fixture = TestBed.createComponent(IconHost);
    fixture.detectChanges();
    await fixture.whenStable();

    const svg = fixture.nativeElement.querySelector('svg') as SVGSVGElement;
    expect(svg).toBeTruthy();
    expect(svg.getAttribute('width')).toBe('18');
    expect(svg.getAttribute('height')).toBe('18');
    expect(svg.getAttribute('stroke-width')).toBe('1.75');
    expect(svg.getAttribute('aria-hidden')).toBe('true');
    expect(svg.classList.contains('lucide')).toBeTrue();
    expect(svg.classList.contains('lucide-activity')).toBeTrue();
    expect(svg.classList.contains('home-search-icon')).toBeTrue();
    expect(svg.querySelector('path, circle, line, polyline, rect, ellipse')).toBeTruthy();
  });
});
