// Renders the app icons from one original SVG design (silver can, red band,
// black background). Run with `npm run icons`; the PNGs are committed.
import sharp from 'sharp';
import { writeFileSync } from 'node:fs';

function svg({ scale = 1, rounded = false } = {}) {
  const s = 512;
  const w = 210 * scale, h = 340 * scale;
  const x = (s - w) / 2, y = (s - h) / 2 + 6 * scale;
  const r = 34 * scale;
  const band = y + h * 0.42, bandH = h * 0.2;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${s} ${s}" width="${s}" height="${s}">
  <defs>
    <linearGradient id="silver" x1="0" x2="1">
      <stop offset="0" stop-color="#8d8f96"/>
      <stop offset="0.28" stop-color="#f4f5f7"/>
      <stop offset="0.55" stop-color="#c3c5cb"/>
      <stop offset="1" stop-color="#6f7178"/>
    </linearGradient>
    <linearGradient id="red" x1="0" x2="1">
      <stop offset="0" stop-color="#9e0c1f"/>
      <stop offset="0.3" stop-color="#e8283f"/>
      <stop offset="1" stop-color="#8a0a1a"/>
    </linearGradient>
    <clipPath id="can"><rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}"/></clipPath>
  </defs>
  <rect width="${s}" height="${s}" ${rounded ? 'rx="112"' : ''} fill="#0d0d0f"/>
  <rect x="${x + w * 0.12}" y="${y - 14 * scale}" width="${w * 0.76}" height="${30 * scale}" rx="${12 * scale}" fill="#a9abb1"/>
  <rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}" fill="url(#silver)"/>
  <g clip-path="url(#can)">
    <path d="M ${x - 10} ${band + bandH * 0.35} Q ${s / 2} ${band - bandH * 0.45} ${x + w + 10} ${band + bandH * 0.1}
             L ${x + w + 10} ${band + bandH * 1.0} Q ${s / 2} ${band + bandH * 0.25} ${x - 10} ${band + bandH * 1.2} Z" fill="url(#red)"/>
    <rect x="${x + w * 0.2}" y="${y}" width="${w * 0.07}" height="${h}" fill="#ffffff" opacity="0.35"/>
  </g>
  <circle cx="${x + w * 0.72}" cy="${y + h * 0.2}" r="${9 * scale}" fill="#ffffff" opacity="0.55"/>
  <circle cx="${x + w * 0.62}" cy="${y + h * 0.29}" r="${6 * scale}" fill="#ffffff" opacity="0.45"/>
  <circle cx="${x + w * 0.78}" cy="${y + h * 0.33}" r="${4.5 * scale}" fill="#ffffff" opacity="0.4"/>
</svg>`;
}

const out = 'public/icons';
const full = Buffer.from(svg());
const mask = Buffer.from(svg({ scale: 0.78 }));
await sharp(full).resize(192).png().toFile(`${out}/icon-192.png`);
await sharp(full).resize(512).png().toFile(`${out}/icon-512.png`);
await sharp(mask).resize(512).png().toFile(`${out}/icon-maskable-512.png`);
await sharp(mask).resize(180).flatten({ background: '#0d0d0f' }).png().toFile(`${out}/apple-touch-icon.png`);
writeFileSync(`${out}/icon.svg`, svg({ rounded: true }));
console.log('icons written to', out);
