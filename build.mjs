// Puts the font and the Lucide icons into page.html, so the speaker serves one file.
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
const [font, icons, version, source] = process.argv.slice(2);
const names = ['power', 'play', 'pause', 'minus', 'plus', 'search', 'speaker', 'users', 'x', 'check', 'pencil', 'settings', 'chevron-left', 'chevron-right', 'music', 'bluetooth', 'tv', 'skip-back', 'skip-forward'];
const map = Object.fromEntries(names.map((n) => { const s = readFileSync(`${icons}/${n}.svg`, 'utf8'); return [n, s.slice(s.indexOf('<svg')).replace(/^<svg[^>]*>/, '<svg viewBox="0 0 24 24" aria-hidden="true">').replace(/\s*\n\s*/g, '')]; }));
const face = `@font-face{font-family:"Inter Variable";font-weight:100 900;font-display:swap;src:url(data:font/woff2;base64,${readFileSync(font).toString('base64')}) format("woff2")}`;
mkdirSync('dist', { recursive: true });
writeFileSync('dist/index.html', readFileSync('page.html', 'utf8').replace('/*VERSION*/', version).replace('/*ICON*/', readFileSync('icon.svg').toString('base64')).replace('/*ICON180*/', readFileSync('icon-180.png').toString('base64')).replace('/*SOURCE*/', source).replace('/*FONT*/', () => face).replace('/*ICONS*/{}', () => JSON.stringify(map)));
