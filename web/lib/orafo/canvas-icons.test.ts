import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import * as icons from '../../components/canvas/canvas-icons';
import type { CanvasIconComponent, CanvasIconName } from '../../components/canvas/canvas-icons';

describe('shared canvas icon rendering', () => {
  it('renders every named export from its original geometry', () => {
    for (const name of Object.keys(icons.iconDefinitions) as CanvasIconName[]) {
      const component = icons[name as keyof typeof icons] as CanvasIconComponent;
      expect(component, name).toBeDefined();
      const html = renderToStaticMarkup(createElement(component));
      expect(html, name).toContain(`data-canvas-icon="${name}"`);
      expect(html, name).toContain('viewBox="0 0 24 24"');
      expect(html, name).toContain('aria-hidden="true"');
      expect(html, name).toContain('focusable="false"');
    }
  });

  it('keeps named icons available to assistive technology', () => {
    for (const naming of [{ 'aria-label': '视频' }, { 'aria-labelledby': 'video-label' }]) {
      const html = renderToStaticMarkup(createElement(icons.CanvasIcon, { name: 'Video', ...naming }));
      expect(html).not.toContain('aria-hidden="true"');
    }
    expect(renderToStaticMarkup(createElement(icons.Video, { 'aria-label': '视频' }))).not.toContain('aria-hidden="true"');
    expect(renderToStaticMarkup(createElement(icons.CanvasMotionIcon, { glyph: 'orbit', 'aria-label': '环绕' }))).not.toContain('aria-hidden="true"');
  });

  it('preserves caller attributes and scales absolute stroke width', () => {
    const html = renderToStaticMarkup(createElement(icons.Image, {
      size: 16, strokeWidth: 2, absoluteStrokeWidth: true, className: 'selected-icon', 'aria-hidden': false,
    }));
    expect(html).toContain('width="16"');
    expect(html).toContain('height="16"');
    expect(html).toContain('stroke-width="3"');
    expect(html).toContain('class="selected-icon"');
    expect(html).toContain('aria-hidden="false"');
  });

  it('keeps semantic aliases identical and playback distinct from video media', () => {
    expect(icons.ImageIcon).toBe(icons.Image);
    expect(icons.SquarePlay).toBe(icons.Video);
    expect(icons.Music2).toBe(icons.Music);
    expect(icons.iconDefinitions.Video.nodes).not.toEqual(icons.iconDefinitions.Play.nodes);
    expect(icons.iconDefinitions.Repaint.nodes).not.toEqual(icons.iconDefinitions.ExtractFrame.nodes);
  });

  it('renders all camera movements and preserves the unknown-movement fallback', () => {
    for (const glyph of Object.keys(icons.motionDefinitions)) {
      const html = renderToStaticMarkup(createElement(icons.CanvasMotionIcon, { glyph }));
      expect(html, glyph).toContain(`data-canvas-motion="${glyph}"`);
      expect(html, glyph).not.toContain('undefined');
    }
    const known = renderToStaticMarkup(createElement(icons.CanvasMotionIcon, { glyph: 'text' }));
    const fallback = renderToStaticMarkup(createElement(icons.CanvasMotionIcon, { glyph: 'future' }));
    expect(fallback.replace('data-canvas-motion="future"', 'data-canvas-motion="text"')).toBe(known);
  });
});
