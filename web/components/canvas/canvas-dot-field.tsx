"use client";

import { useEffect, useRef } from 'react';
import { DOT_SPACING, dotIndexRange, impactKey, stepImpactField, type ImpactParticle } from '@/lib/orafo/dot-field';

const TONES = {
  work: { color: 'rgba(255, 255, 255, 0.09)', radius: 0.65 },
  start: { color: 'rgba(255, 255, 255, 0.141)', radius: 0.85 },
};

export function CanvasDotField({ pan, zoom, active, tone }: { pan: { x: number; y: number }; zoom: number; active: boolean; tone: 'work' | 'start' }) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const viewRef = useRef({ pan, zoom, active, tone });
  const wakeRef = useRef(() => {});
  viewRef.current = { pan, zoom, active, tone };

  useEffect(() => {
    const canvas = canvasRef.current;
    const stage = canvas?.parentElement;
    if (!canvas || !stage) return;
    const context = canvas.getContext('2d');
    if (!context) return;

    const pointer = { x: 0, y: 0, vx: 0, vy: 0, inside: false, t: 0, seen: false };
    const particles = new Map<string, ImpactParticle>();
    const reduced = window.matchMedia('(prefers-reduced-motion: reduce)');
    let frame = 0;
    let running = false;
    let last = performance.now();
    let width = 0;
    let height = 0;
    let dpr = 1;

    const resize = () => {
      width = canvas.clientWidth;
      height = canvas.clientHeight;
      dpr = Math.min(window.devicePixelRatio || 1, 2);
      const bitmapWidth = Math.max(1, Math.round(width * dpr));
      const bitmapHeight = Math.max(1, Math.round(height * dpr));
      if (canvas.width !== bitmapWidth || canvas.height !== bitmapHeight) {
        canvas.width = bitmapWidth;
        canvas.height = bitmapHeight;
      }
    };

    const draw = () => {
      if (width < 1 || height < 1) return;
      const view = viewRef.current;
      const spacing = DOT_SPACING * view.zoom / 100;
      const ink = TONES[view.tone];
      context.setTransform(dpr, 0, 0, dpr, 0, 0);
      context.clearRect(0, 0, width, height);
      if (!(spacing > 1)) return;
      const layers = view.tone === 'start'
        ? [
          { color: ink.color, radius: ink.radius },
          { color: 'rgba(255, 255, 255, 0.28)', radius: ink.radius * 1.7 },
          { color: 'rgba(255, 255, 255, 0.55)', radius: ink.radius * 2.4 },
        ]
        : [
          { color: ink.color, radius: ink.radius },
          { color: 'rgba(255, 255, 255, 0.22)', radius: ink.radius * 1.7 },
          { color: 'rgba(255, 255, 255, 0.48)', radius: ink.radius * 2.4 },
        ];
      const paths = [new Path2D(), new Path2D(), new Path2D()];
      const streak = new Path2D();
      let streaking = false;
      const columns = dotIndexRange(view.pan.x, width, spacing);
      const rows = dotIndexRange(view.pan.y, height, spacing);
      for (let column = columns.start; column <= columns.end; column += 1) {
        const restX = view.pan.x + (column + 0.5) * spacing;
        for (let row = rows.start; row <= rows.end; row += 1) {
          const restY = view.pan.y + (row + 0.5) * spacing;
          const particle = particles.get(impactKey(column, row));
          const x = restX + (particle?.x ?? 0);
          const y = restY + (particle?.y ?? 0);
          let level = 0;
          if (particle) {
            const shift = Math.hypot(particle.x, particle.y);
            const speed = Math.hypot(particle.vx, particle.vy);
            const energy = Math.max(shift, speed * 0.035);
            level = energy >= 16 ? 2 : energy >= 6 ? 1 : 0;
            if (speed > 220 && energy >= 8) {
              const len = Math.min(14, speed * 0.014);
              const inv = len / speed;
              streak.moveTo(x, y);
              streak.lineTo(x - particle.vx * inv, y - particle.vy * inv);
              streaking = true;
            }
          }
          const radius = layers[level].radius;
          paths[level].moveTo(x + radius, y);
          paths[level].arc(x, y, radius, 0, Math.PI * 2);
        }
      }
      if (streaking) {
        context.strokeStyle = view.tone === 'start' ? 'rgba(255, 255, 255, 0.34)' : 'rgba(255, 255, 255, 0.28)';
        context.lineWidth = 0.8;
        context.lineCap = 'round';
        context.stroke(streak);
      }
      for (let level = 0; level < layers.length; level += 1) {
        context.fillStyle = layers[level].color;
        context.fill(paths[level]);
      }
    };

    const tick = (now: number) => {
      const dt = Math.min(0.05, Math.max(0, (now - last) / 1000));
      last = now;
      const view = viewRef.current;
      if (!view.active || reduced.matches) {
        particles.clear();
        pointer.inside = false;
        pointer.vx = 0;
        pointer.vy = 0;
        resize();
        draw();
        running = false;
        return;
      }
      if (!pointer.inside || now - pointer.t > 80) {
        pointer.vx = 0;
        pointer.vy = 0;
      }
      const spacing = DOT_SPACING * view.zoom / 100;
      stepImpactField(particles, pointer, view.pan, spacing, dt);
      resize();
      draw();
      const moving = pointer.inside && Math.hypot(pointer.vx, pointer.vy) > 40;
      if (particles.size > 0 || moving) frame = requestAnimationFrame(tick);
      else running = false;
    };

    const wake = () => {
      if (running) return;
      running = true;
      last = performance.now();
      frame = requestAnimationFrame(tick);
    };
    wakeRef.current = wake;

    const onMove = (event: PointerEvent) => {
      if (reduced.matches || !viewRef.current.active) return;
      const rect = stage.getBoundingClientRect();
      const x = event.clientX - rect.left;
      const y = event.clientY - rect.top;
      const next = x >= 0 && y >= 0 && x <= rect.width && y <= rect.height;
      const now = performance.now();
      if (!pointer.seen) {
        pointer.seen = true;
        pointer.x = x;
        pointer.y = y;
        pointer.inside = next;
        pointer.t = now;
        return;
      }
      if (!next && !pointer.inside) return;
      const elapsed = (now - pointer.t) / 1000;
      if (next && pointer.inside && elapsed > 0 && elapsed < 0.08) {
        let vx = (x - pointer.x) / elapsed;
        let vy = (y - pointer.y) / elapsed;
        const speed = Math.hypot(vx, vy);
        if (speed > 2600) {
          const scale = 2600 / speed;
          vx *= scale;
          vy *= scale;
        }
        pointer.vx = vx;
        pointer.vy = vy;
      } else {
        pointer.vx = 0;
        pointer.vy = 0;
      }
      pointer.x = x;
      pointer.y = y;
      pointer.inside = next;
      pointer.t = now;
      wake();
    };
    const onLeave = (event?: Event) => {
      if (event instanceof PointerEvent && event.relatedTarget) return;
      if (!pointer.inside && particles.size === 0) return;
      pointer.inside = false;
      pointer.vx = 0;
      pointer.vy = 0;
      wake();
    };

    const observer = new ResizeObserver(() => wake());
    observer.observe(stage);
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerout', onLeave);
    window.addEventListener('blur', onLeave);
    reduced.addEventListener('change', wake);
    wake();

    return () => {
      running = false;
      cancelAnimationFrame(frame);
      observer.disconnect();
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerout', onLeave);
      window.removeEventListener('blur', onLeave);
      reduced.removeEventListener('change', wake);
      if (wakeRef.current === wake) wakeRef.current = () => {};
    };
  }, []);

  useEffect(() => { wakeRef.current(); }, [pan.x, pan.y, zoom, active, tone]);

  return <canvas ref={canvasRef} className="canvas-dot-field" aria-hidden="true" style={{ backgroundImage: 'none' }} />;
}
