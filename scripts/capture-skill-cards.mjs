// Render the social sharing cards for the docs site's skill pages: one 1200 × 630 PNG per built-in skill
// (docs/assets/og/skills/<slug>.png) and one for the /skills/ index (docs/assets/og/skills.png). hooks/docs.py points
// each page's og:image at its card, and hooks/docs_test.py fails when a built-in skill has none.
// Run after `npm --prefix web ci`, whenever a built-in skill is added or its description changes:
//   node scripts/capture-skill-cards.mjs
import { createRequire } from "node:module";
import { mkdir, readFile, readdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { join } from "node:path";

const { chromium } = createRequire(new URL("../web/package.json", import.meta.url))("@playwright/test");
const root = fileURLToPath(new URL("..", import.meta.url));
const skillsDir = join(root, "internal/api/builtin_skills");
const output = join(root, "docs/assets/og");
const only = process.argv.find((arg) => arg.startsWith("--only="))?.slice(7).split(",");

// The site's light tokens (docs/assets/stylesheets/reet.css); a card is an image, so it cannot follow a theme.
const paper = "#f6f5f0", ink = "#24231f", muted = "#6b6a60", accent = "#b84216", line = "#deddd4";

const font = async (file) => `data:font/woff2;base64,${(await readFile(join(root, "docs/assets/fonts", file))).toString("base64")}`;
const fonts = `
  @font-face { font-family: Fraunces; font-weight: 600; src: url(${await font("fraunces-latin-600-normal.woff2")}); }
  @font-face { font-family: Plex; font-weight: 400; src: url(${await font("ibm-plex-sans-latin-400-normal.woff2")}); }
  @font-face { font-family: Plex; font-weight: 600; src: url(${await font("ibm-plex-sans-latin-600-normal.woff2")}); }
  @font-face { font-family: PlexMono; font-weight: 400; src: url(${await font("ibm-plex-mono-latin-400-normal.woff2")}); }`;
const escape = (text) => text.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
const rose = (fill, heart) =>
  `<svg width="64" height="64" viewBox="-50 -50 100 100">${[0, 72, 144, 216, 288]
    .map((turn) => `<path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform="rotate(${turn})" fill="${fill}" stroke="${fill}" stroke-width="5" stroke-linejoin="round"/>`)
    .join("")}<circle r="13" fill="${fill}"/><circle r="7.5" fill="${heart}"/></svg>`;

const frame = (body) => `<!doctype html><html><head><meta charset="utf-8"><style>${fonts}
  * { box-sizing: border-box; margin: 0; }
  body { width: 1200px; height: 630px; overflow: hidden; background: ${paper}; color: ${ink}; font-family: Plex, sans-serif; }
  .card { position: relative; display: grid; grid-template-columns: 136px 1fr; gap: 64px; height: 100%; padding: 0 80px 0 72px; }
  .spine { display: flex; justify-content: center; height: 500px; padding-top: 44px; background: ${accent};
    clip-path: polygon(0 0, 100% 0, 100% 100%, 50% calc(100% - 44px), 0 100%); }
  .main { display: flex; flex-direction: column; padding: 60px 0 56px; min-width: 0; }
  .brand { font: 600 34px/1 Plex, sans-serif; letter-spacing: -0.01em; }
  .brand span { color: ${accent}; }
  .eyebrow { margin-top: 44px; color: ${accent}; font: 400 21px/1 PlexMono, monospace; letter-spacing: 0.14em; text-transform: uppercase; }
  h1 { margin-top: 18px; font: 600 var(--size, 84px)/1.02 Fraunces, serif; letter-spacing: -0.028em; }
  .desc { margin-top: 22px; color: ${muted}; font-size: 27px; line-height: 1.4; display: -webkit-box; -webkit-line-clamp: var(--lines, 3); -webkit-box-orient: vertical; overflow: hidden; }
  .foot { margin-top: auto; padding-top: 22px; border-top: 2px solid ${line}; font: 400 23px/1 PlexMono, monospace; color: ${ink}; }
</style></head><body>${body}</body></html>`;

const skillCard = (slug, description) => {
  // Long names wrap at their hyphens rather than mid-word, and get a smaller face so two lines still leave room.
  const size = slug.length > 26 ? 64 : slug.length > 18 ? 74 : 88;
  return frame(`<div class="card"><div class="spine">${rose(paper, accent)}</div><div class="main">
    <div class="brand">reet<span>.sh</span></div>
    <div class="eyebrow">Agent skill · by eyupio</div>
    <h1 style="--size:${size}px">${escape(slug).replaceAll("-", "-<wbr>")}</h1>
    <p class="desc" style="--lines:${size < 74 ? 2 : 3}">${escape(description)}</p>
    <div class="foot">reet.sh/eyupio/${escape(slug)}</div></div></div>`);
};

// No count on the card: it would go stale when a skill is added and only that skill's card is rendered.
const indexCard = () => {
  const lengths = [300, 250, 236, 210, 196, 188, 172, 166, 158];
  const rack = lengths.map((h, i) => `<div style="width:46px;height:${h}px;background:${i ? ink : accent};clip-path:polygon(0 0,100% 0,100% 100%,50% calc(100% - 18px),0 100%)"></div>`).join("");
  return frame(`<div class="card" style="grid-template-columns:1fr 520px;gap:40px;padding:0 72px"><div class="main">
    <div class="brand">reet<span>.sh</span></div>
    <div class="eyebrow">Agent skills</div>
    <h1 style="--size:78px">Pick a skill off the rack.</h1>
    <p class="desc">Built into every reet controller. Install one, or have your agent use it once without installing.</p>
    <div class="foot">reet.sh/skills</div></div>
    <div style="padding-top:96px"><div style="height:6px;background:${muted};border-radius:3px"></div>
    <div style="display:flex;gap:12px;padding:0 6px">${rack}</div></div></div>`);
};

const skills = [];
for (const slug of (await readdir(skillsDir)).sort()) {
  const text = await readFile(join(skillsDir, slug, "SKILL.md"), "utf8");
  const front = text.replace(/^---\n/, "").split("\n---")[0];
  skills.push({ slug, description: (front.match(/^description:(.*)$/m)?.[1] ?? "").trim() });
}

await mkdir(join(output, "skills"), { recursive: true });
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || undefined });
const page = await browser.newPage({ viewport: { width: 1200, height: 630 }, deviceScaleFactor: 1 });
const shoot = async (html, path) => {
  await page.setContent(html);
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path });
  console.log(path.slice(root.length));
};
if (!only || only.includes("index")) await shoot(indexCard(), join(output, "skills.png"));
for (const { slug, description } of skills) {
  if (!only || only.includes(slug)) await shoot(skillCard(slug, description), join(output, "skills", `${slug}.png`));
}
await browser.close();
