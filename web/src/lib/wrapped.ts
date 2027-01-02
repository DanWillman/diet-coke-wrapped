// Wrapped: types from GET /api/wrapped/{year}, text helpers, and PNG export.
import { flushSync, mount, unmount, type Component } from 'svelte';

export interface Card { kind: string; data: any }
export interface Persona { key: string; name: string; reason: string; score: number; runners_up: string[] }
export interface Wrapped {
  year: number; final: boolean; from: string; to: string; sample?: string;
  persona: Persona | null; cards: Card[];
}

export const SAMPLES = [
  { kind: 'full', label: 'Full year' },
  { kind: 'sparse', label: 'Sparse' },
  { kind: 'single', label: 'One drink' },
  { kind: 'empty', label: 'Empty' },
] as const;

export const W = 1080;
export const H = 1920;

export const COLORS = {
  bg: '#0b0b0d',
  panel: '#1a1a1f',
  silver: '#d4d4da',
  muted: '#8b8b94',
  red: '#e0203a',
  white: '#ffffff',
};
export const FONT = "system-ui, -apple-system, 'Helvetica Neue', Helvetica, Arial, sans-serif";

/** Split text into lines of at most max characters, on word boundaries. */
export function wrap(text: string, max: number): string[] {
  const lines: string[] = [];
  let line = '';
  for (const word of text.split(/\s+/).filter(Boolean)) {
    if (!line) line = word;
    else if ((line + ' ' + word).length <= max) line += ' ' + word;
    else { lines.push(line); line = word; }
  }
  if (line) lines.push(line);
  return lines;
}

export function num(n: number, digits = 0): string {
  return n.toLocaleString('en-US', { minimumFractionDigits: digits, maximumFractionDigits: digits });
}

export function hour12(h: number): string {
  if (h === 0) return '12 AM';
  if (h === 12) return '12 PM';
  return h < 12 ? `${h} AM` : `${h - 12} PM`;
}

export function clock(minute: number): string {
  const h = Math.floor(minute / 60), m = minute % 60;
  return `${h % 12 === 0 ? 12 : h % 12}:${String(m).padStart(2, '0')} ${h < 12 ? 'AM' : 'PM'}`;
}

export const MONTHS_LONG = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
export const WEEKDAYS_LONG = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

export function longDate(d: string): string {
  const [y, m, day] = d.split('-').map(Number);
  return new Date(y, m - 1, day).toLocaleDateString('en-US', { month: 'long', day: 'numeric' });
}

export function shortDate(d: string): string {
  const [y, m, day] = d.split('-').map(Number);
  return new Date(y, m - 1, day).toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
}

export function money(cents: number): string {
  return (cents / 100).toLocaleString('en-US', { style: 'currency', currency: 'USD' });
}

/** Ease-out so counters land gently. */
export function ease(t: number): number {
  return 1 - Math.pow(1 - Math.min(1, Math.max(0, t)), 3);
}

/** Fade-in for an element that starts at `start` (0–1) of the card's animation. */
export function fade(p: number, start: number, span = 0.3): number {
  return Math.min(1, Math.max(0, (p - start) / span));
}

export function prefersReducedMotion(): boolean {
  return typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;
}

/**
 * Render a card component to a 1080×1920 PNG. The same component draws the
 * on-screen card; here it is mounted off-screen with its animation finished.
 */
export async function renderPNG<P extends Record<string, any>>(component: Component<P>, props: P): Promise<Blob> {
  const host = document.createElement('div');
  const inst = mount(component, { target: host, props });
  flushSync();
  const svg = host.querySelector('svg');
  if (!svg) throw new Error('card did not render');
  svg.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
  svg.setAttribute('width', String(W));
  svg.setAttribute('height', String(H));
  const xml = new XMLSerializer().serializeToString(svg);
  unmount(inst);

  const img = new Image();
  img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(xml);
  await img.decode();
  const canvas = document.createElement('canvas');
  canvas.width = W;
  canvas.height = H;
  const ctx = canvas.getContext('2d')!;
  ctx.fillStyle = COLORS.bg;
  ctx.fillRect(0, 0, W, H);
  ctx.drawImage(img, 0, 0, W, H);
  return new Promise((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('export failed'))), 'image/png'));
}

/** Share a prepared file, falling back to a download. Call straight from a tap. */
export async function shareFile(file: File, title: string): Promise<'shared' | 'downloaded' | 'cancelled'> {
  if (typeof navigator.canShare === 'function' && navigator.canShare({ files: [file] })) {
    try {
      await navigator.share({ files: [file], title });
      return 'shared';
    } catch (e) {
      if ((e as Error).name === 'AbortError') return 'cancelled';
    }
  }
  const url = URL.createObjectURL(file);
  const a = document.createElement('a');
  a.href = url;
  a.download = file.name;
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
  return 'downloaded';
}
