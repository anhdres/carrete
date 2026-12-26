'use strict';
/* ---------- settings ---------- */
// Each setting is a callout on the drawing, to a fixed point or to the carrete (changer.js): on or off, and one of five levels. Its texts are in i18n.js.
const five = (...v) => v;
const SETTINGS = [
  { id: 'dust', on: 1, at: 3, levels: five(.35, .65, 1, 1.4, 1.9) },
  { id: 'grain', to: 'gate', on: 1, at: 3, levels: five(.35, .65, 1, 1.4, 1.9) },
  { id: 'scratches', on: 1, at: 3, levels: five(.35, .65, 1, 1.4, 1.9) },
  { id: 'edges', on: 1, at: 3, levels: five(.35, .65, 1, 1.4, 1.9) },
  { id: 'auto', to: 'changer', on: 0, at: 2, levels: five(5, 8, 12, 20, 30) },
  { id: 'warm', to: 'top', on: 1, at: 3, levels: five(.17, .33, .5, .75, 1) },
  { id: 'breathe', to: 'lens', on: 1, at: 3, levels: five(.4, .7, 1, 1.5, 2.2) },
  { id: 'change', to: 'body', on: 1, at: 3, levels: five(.1, .2, .35, .6, 1) },
  { id: 'fan', to: 'base', on: 1, at: 2, levels: five(.12, .25, .45, .7, 1) },
  { id: 'clip', to: 'arm', on: 1, at: 3, levels: five(.25, .5, .8, 1, 1.3) },
];
const FACTORY = Object.fromEntries(SETTINGS.flatMap(s => [[s.id, s.on], [s.id + 'At', s.at]]));
// The person's own set, kept as it is while `factory` puts the other one to use.
let settings = { v: 2, lang: 0, factory: 1, ...FACTORY }, inUse = FACTORY;
const level = id => inUse[id] ? SETTINGS.find(s => s.id === id).levels[inUse[id + 'At'] - 1] : 0;

/* ---------- library ---------- */
const PITCH = 30;                                // from one box to the next, in sheet units
const TRAY = 50;                                 // slides per carrete
let folders = [], cars = [], boxes = [], home = '';
let car = 0, slide = 0, opened = false;

const esc = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);

function setLibrary(lib) {
  home = lib.home; folders = lib.folders; cars = []; boxes = []; car = 0; slide = 0; opened = false;
  for (const f of folders) {
    const n = f.photos.length, mine = [];
    for (let from = 0; from < n; from += TRAY) {
      const names = f.photos.slice(from, from + TRAY);
      mine.push({ id: cars.length, folder: f, from, photos: names.map((name, i) => ({ name, index: f.start + from + i })) });
      cars.push(mine.at(-1));
    }
    for (let i = 0; i < mine.length; i += 2) boxes.push({ folder: f, cars: mine.slice(i, i + 2), nth: i / 2 + 1, of: Math.ceil(mine.length / 2) });
  }
  drawLibrary();
}
function drawLibrary() {
  const total = cars.reduce((a, c) => a + c.photos.length, 0), clips = cars.reduce((a, c) => a + c.photos.filter(isVideo).length, 0), skipped = folders.reduce((a, f) => a + f.skipped, 0);
  const what = [total > clips && T.count(total - clips), clips && T.films(clips)].filter(Boolean);
  $('home').innerHTML = !home ? '' : `<b>${esc(home)}</b>${total ? T.contents(what, cars.length) : T.nothing}${skipped ? '<br>' + T.skipped(skipped) : ''}`;
  drawPick();
  if (!cars.length) document.body.classList.add('empty');      // nothing on the light table until the first preview is there
  $('boxes').innerHTML = !home ? `<p id="none">${drawNotice()}${T.noneOpen}</p>` : `${drawCaseParts()}<div id="row">${boxes.map((b, i) => {
    const text = c => c.photos.length > 1 ? `${c.from + 1}–${c.from + c.photos.length}` : `${c.from + 1}`;
    const first = b.cars[0].from + 1, last = b.cars.at(-1).from + b.cars.at(-1).photos.length;
    return `<div class="box" style="left:${i * PITCH}rem">${drawBox(b.cars.map(c => ({ id: c.id, aria: esc(`${c.folder.name}, ${text(c)}`) })), first, last, b.folder.name + first)}` +
      `<p><b>${esc(b.folder.name)}</b><span>${b.of > 1 ? T.box(b.nth, b.of, first, last) : T.count(b.folder.photos.length)}</span></p></div>`;
  }).join('')}</div>`;
  showShelf();
}

// The button to open a folder. Once there is one, only a small folder beside its name.
function drawPick() {
  $('pick').classList.toggle('icon', !!home);
  $('pick').innerHTML = home ? drawFolder() : T.choose;
  $('pick').title = home ? T.change : ''; $('pick').setAttribute('aria-label', home ? T.change : T.choose);
}

// What the hand does on the sheet is heard, very low: a box that opens, a piece laid on the light table, never twice alike.
let openBox = -1, touched = null, touchedAt = -1;
function touch(name, kinds, gain) {
  const since = now() - touchedAt;
  if (!ac || since < .07) return;                // with an arrow held down they do not pile up
  touchedAt = now();
  play(name + (1 + Math.floor(Math.random() * kinds)), gain * (since < .25 ? .6 : 1) * (.85 + .3 * Math.random()), 0, .94 + .12 * Math.random());
}
// Shows where the person went, with its sound. While it projects, the projector is what sounds.
function moved() {
  const box = openBox, piece = touched;
  showShelf();
  if (projecting()) return;
  if (!opened && openBox !== box) touch('box', 2, .22);
  else if (touched !== piece) touch('tap', 4, .16);
}
function showShelf() {
  $('boxes').hidden = opened; $('tray').hidden = !opened;
  if (opened) drawTray(); else {
    document.querySelectorAll('.car').forEach(g => {
      const sel = +g.dataset.car === car;
      g.classList.toggle('sel', sel); g.setAttribute('aria-selected', sel);
    });
    const b = boxes.findIndex(x => x.cars.some(c => c.id === car));
    document.querySelectorAll('.box').forEach((d, i) => {
      d.classList.toggle('ready', i === b && d.classList.contains('open'));      // between its two carretes the lid is already down
      d.classList.toggle('open', i === b);
    });
    openBox = b;
    const shift = clamp(b * PITCH - 2 * PITCH, 0, Math.max(0, boxes.length * PITCH - 150));
    if ($('row')) $('row').style.transform = `translateX(${-shift}rem)`;
  }
  const at = shown(); touched = cars[at.car]?.photos[at.slide];
  legend(); preview(); syncProjector();
  if (projecting()) follow();
}

/* ---------- open carrete ---------- */
const thumbs = new Map();
let trayDrawn = -1, thumbRun = 0;
function drawTray() {
  const c = cars[car], pitch = TRAY_VIEW.pitch;
  if (trayDrawn !== car) {
    trayDrawn = car;
    let rail = '';                               // its places are numbered from 1 to 50 on every carrete
    for (let i = 0; i < TRAY; i++) if (i === 0 || (i + 1) % 5 === 0) rail += `<span style="left:${1.9 + i * pitch}rem">${i + 1}</span>`;
    // From the back to the front: each slide, then the rib that parts it from the next one. Empty places have their ribs too.
    const rib = i => `<b class="rib" style="left:${(4 + Math.max(0, i + .6) * pitch).toFixed(2)}rem"></b>`;
    $('tray').innerHTML = `<h2></h2>${rib(-1)}${[...Array(TRAY).keys()].map(i => (c.photos[i] ? `<div class="slide${isVideo(c.photos[i]) ? ' clip' : ''}" role="option" data-slide="${i}" style="left:${4.6 + i * pitch}rem"><i></i></div>` : '') + rib(i)).join('')}<div id="rail">${rail}</div>${drawTrayFront()}`;
    loadThumbs(c);
  }
  $('tray').querySelectorAll('.slide').forEach((d, i) => { d.classList.toggle('sel', i === slide); d.setAttribute('aria-selected', i === slide); });
  $('tray').querySelector('h2').innerHTML = `${esc(c.folder.name)} <span>&nbsp; ${T.place(c.from + slide + 1, c.folder.photos.length)}</span>`;
}
// The ones nearest to the current slide come first, a few at a time. The picture on the light table goes before them.
const HANDS = clamp(Math.floor((navigator.hardwareConcurrency || 4) / 2), 1, 4);
async function loadThumbs(c) {
  const run = ++thumbRun;
  const order = c.photos.map((p, i) => i).sort((a, b) => Math.abs(a - slide) - Math.abs(b - slide));
  const hand = async () => {
    while (order.length) {
      const i = order.shift(), p = c.photos[i];
      if (!thumbs.has(p.index)) {
        while (away() || previewing || (on && busy)) { await sleep(away() ? .5 : .02); if (run !== thumbRun) return; }     // never while projecting
        try {
          const cv = await drawThumb(p);
          if (run !== thumbRun) return;
          if (thumbs.size > 400) thumbs.delete(thumbs.keys().next().value);
          thumbs.set(p.index, cv);
        } catch { continue; }
      }
      if (run !== thumbRun) return;
      $('tray').querySelector(`[data-slide="${i}"]`)?.replaceChildren(thumbs.get(p.index));
    }
  };
  for (let n = 0; n < HANDS; n++) hand();
}
async function drawThumb(p) {
  const clip = isVideo(p), bmp = clip ? (await clipStill(p)).bitmap : await photoBitmap(p, 170, 170, '&small'), cv = document.createElement('canvas');
  const [w, h] = clip ? [8.9, 6.2] : [9.7, 9.7], a = bmp.width / bmp.height, wide = Math.min(w, h * a);
  cv.width = Math.round(Math.min(170, 170 * a)); cv.height = Math.round(cv.width / a);
  cv.style.width = wide + 'rem'; cv.style.height = wide / a + 'rem';
  cv.getContext('2d').drawImage(bmp, 0, 0, cv.width, cv.height); cv.whole = bmp.whole || [bmp.width, bmp.height]; bmp.close?.();
  return cv;
}
// For a small one the program may send the photo's own thumbnail, and then it tells the size of the whole photo.
async function photoBitmap(p, w, h, small = '') {
  const r = await fetch(source(p) + small), quarters = p.turned || 0;
  if (quarters & 1) [w, h] = [h, w];
  if (!r.ok) throw new Error(await r.text());
  const bmp = await createImageBitmap(await r.blob());
  const k = Math.min(1, w / bmp.width, h / bmp.height);
  const out = await createImageBitmap(bmp, { resizeWidth: Math.max(1, Math.round(bmp.width * k)), resizeHeight: Math.max(1, Math.round(bmp.height * k)), resizeQuality: 'medium' });
  const whole = r.headers.get('X-Whole')?.split(' ').map(Number) || [bmp.width, bmp.height];
  if (quarters & 1) whole.reverse();
  bmp.close();
  return Object.assign(upright(out, quarters), { whole });
}

/* ---------- the picture on the wall: a live preview with the current settings ---------- */
let previewKey = null, previewSlide = null, previewTimer = 0, previewing = 0, movedAt = -1, lastIndex = 0, laid = null, spin = null;
const STILL_FILM = { seed: 7, x: 0, y: 0, lines: [.31, -1, .74], flicker: 1 };
const WALL = [900, 620];                         // no preview is larger
// The pieces next to the one on show are made ready while it is looked at, so that the next step finds its own at once.
const pieces = new Map();                        // {done, slide}; slide is null for a file that cannot be read
const readyKey = p => `${home}|${p.index}|${p.version || 0}`;
function prepare(p) {
  const key = readyKey(p);
  if (pieces.has(key)) return pieces.get(key);
  const r = {};
  pieces.set(key, r);
  r.done = (async () => {
    let s = null;
    try {
      if (isVideo(p)) s = await clipStill(p);
      else { const b = await photoBitmap(p, ...WALL); s = { name: p.name, bitmap: b, dirt: makeSlideDirt(p.name, b.width, b.height) }; }
    } catch (e) { console.warn(p.name, e); }
    if (pieces.get(key) === r) r.slide = s; else s?.bitmap.close?.();
  })();
  return r;
}
async function prepareNear(p, key) {
  const d = p.index < lastIndex ? -1 : 1, c = cars[car], all = opened ? [d, 2 * d, -d].map(n => c.photos[slide + n] || (slide + n < 0 ? cars[car - 1]?.photos.at(slide + n) : cars[car + 1]?.photos[slide + n - c.photos.length]))
    : [cars[car + d]?.photos[0], c.photos[1], cars[car - d]?.photos[0]];
  const near = all.filter(Boolean), keep = new Set([p, ...near].map(readyKey));
  for (const [k, r] of pieces) if (!keep.has(k) && (!r.slide || r.slide !== previewSlide)) { pieces.delete(k); r.slide?.bitmap.close?.(); }
  for (const q of near) {
    if (key !== previewKey || away()) return;
    const next = q === near[0];                  // it goes before the thumbnails too
    if (next) previewing++;
    await prepare(q).done;
    if (next) previewing--;
  }
}
// Until the picture is ready its thumbnail stands in for it, as if out of focus.
function standIn(p) {
  const cv = thumbs.get(p.index);
  if (!cv || (spin && p === laid)) return null;
  const film = isVideo(p), [w, h] = cv.whole, k = film ? 1 : Math.min(1, WALL[0] / w, WALL[1] / h);
  const bitmap = new OffscreenCanvas(Math.max(1, Math.round(w * k)), Math.max(1, Math.round(h * k))), g = bitmap.getContext('2d');
  g.imageSmoothingQuality = 'high'; g.drawImage(cv, 0, 0, bitmap.width, bitmap.height);
  return { film, name: p.name, bitmap, dirt: film ? null : makeSlideDirt(p.name, bitmap.width, bitmap.height), standIn: true };
}
// The slide on the light table. While it is projected, the one on the wall; a closed carrete shows its first one.
const shown = () => projecting() ? { car: live.car, slide: live.slide } : { car, slide: opened || casting ? slide : 0 };
function preview() {
  if (away()) return;
  const at = shown(), c = cars[at.car], p = c && c.photos[at.slide];
  const key = p ? readyKey(p) : '';
  if (key === previewKey) { drawPreview(); if (p && previewSlide && !previewSlide.standIn) prepareNear(p, key); return; }
  previewKey = key;
  clearTimeout(previewTimer);
  const show = s => {
    if (key !== previewKey || away()) return false;
    const same = previewSlide?.standIn && laid === p && s && !spin;      // the mount is there already
    previewSlide = s;
    if (!same) { stopSpin(); laid = s && p; layPiece(p, c, s); }
    drawPreview();
    document.body.classList.toggle('empty', !p);
    return true;
  };
  const whole = () => { if (key === previewKey && show(p ? pieces.get(key).slide : null) && p) { prepareNear(p, key); lastIndex = p.index; } };
  const fast = now() - movedAt < .2;
  movedAt = now();
  if (p && pieces.get(key)?.slide !== undefined) { requestAnimationFrame(whole); return; }
  if (p) requestAnimationFrame(() => { if (key === previewKey && pieces.get(key)?.slide === undefined) { const s = standIn(p); if (s) show(s); } });
  previewTimer = setTimeout(async () => {
    previewing++;
    if (p) await prepare(p).done;
    previewing--;
    if (key === previewKey) whole();
  }, fast ? 90 : 0);
}
// R and L turn the piece on the light table; then it is laid again, with its writing the right way up.
function turnLaid(quarters) {
  const at = shown(), c = cars[at.car], p = c && c.photos[at.slide];
  if (!p || p !== laid) return;
  const mine = spin ||= { angle: 0 }, a = previewSlide.bitmap.width / previewSlide.bitmap.height;
  mine.angle += quarters * 90;
  const [, fw, fh] = FILM.frame.map(n => n * FILM.mm), sideways = isVideo(p) && mine.angle % 180;
  document.body.classList.add('turning');
  $('manual').style.setProperty('--turn', mine.angle + 'deg'); $('screen').style.setProperty('--turn', mine.angle + 'deg');
  // A turned clip has to fit in its frame again.
  for (const id of ['manual', 'screen']) $(id).style.setProperty('--fit', sideways ? Math.min(fw, fh / a) / Math.min(fh, fw / a) : 1);
  turnPhoto(p, quarters);
  previewKey = 'turning'; clearTimeout(mine.timer); clearTimeout(previewTimer);
  mine.timer = setTimeout(async () => {
    await writing();
    if (spin !== mine || previewKey !== 'turning') return;
    preview();
  }, 420);
  writing().then(() => { if (trayDrawn === car) loadThumbs(cars[car]); });
}
function stopSpin() {
  if (spin) clearTimeout(spin.timer);
  $('piece').classList.toggle('turned', !!spin);
  spin = null;
  document.body.classList.remove('turning');
}
async function clipStill(p) {
  const s = await openVideo(p);
  s.video.removeAttribute('src'); s.video.load(); s.video.remove();
  return s;
}
// Each piece is laid by hand: never quite where the one before it was, nor quite straight. A pixel or two on a
// common screen. The mount and the live picture on top of it move as one, and nothing is drawn again for it.
let lying = null, lie = { x: 0, y: 0, tilt: 0 };
function layAskew(p) {
  if (p === lying) return;                       // turned with R or L, it stays in its place
  lying = p;
  const some = (last, most) => { let v; do v = (Math.random() * 2 - 1) * most; while (Math.abs(v - last) < most * .5); return v; };
  lie = { x: some(lie.x, .15), y: some(lie.y, .12), tilt: some(lie.tilt, .45) };
  for (const id of ['piece', 'screen']) {
    $(id).style.setProperty('--lie', `${lie.x.toFixed(3)}rem ${lie.y.toFixed(3)}rem`); $(id).style.setProperty('--tilt', lie.tilt.toFixed(3) + 'deg');
  }
}
// Puts the slide mount or the film on the sheet, with the live picture in its window.
function layPiece(p, c, s) {
  const n = p ? c.photos.indexOf(p) + c.from + 1 : '', film = p && isVideo(p), aspect = s ? s.bitmap.width / s.bitmap.height : 1.5;
  layAskew(p);
  const put = (x, y, w, h) => { $('piece').style.transformOrigin = `${x + w / 2}rem ${y + h / 2}rem`; for (const [k, v] of Object.entries({ x, y, w, h })) $('screen').style.setProperty('--' + k, v + 'rem'); return [x, y, w, h]; };
  if (film) {
    const [fx, fw, fh] = FILM.frame.map(n => n * FILM.mm), w = Math.min(fw, fh * aspect), h = w / aspect;
    const [x, y] = put(fx + (fw - w) / 2, (FILM.height - h) / 2, w, h), next = FILM.pitch * FILM.mm;
    const other = d => `<canvas style="left:${x}rem;top:${y + d}rem;width:${w}rem;height:${h}rem"></canvas>`;
    $('piece').innerHTML = `<div class="film">${drawFilm(p.name, next / 2)}${other(-next)}${other(next)}${drawHandwritten(n, p.name, scratch, `right:${(34.7 - fx - fw + .3).toFixed(2)}rem;top:${((FILM.height - next) / 2 - .95).toFixed(2)}rem;`)}</div>`;
  } else {
    const long = 26.4, w = aspect > 1 ? long : long * aspect, h = w / aspect;
    put((34 - w) / 2, (34 - h) / 2, w, h);
    $('piece').innerHTML = `<div class="mount">${n && drawHandwritten(n, p.name, ballpoint)}<p${p ? ` aria-label="${esc(p.name)}"` : ''}>${p ? drawDotMatrix(p.name, 30) || esc(p.name) : ''}</p></div>`;
  }
}
function drawPreview() {
  desk.resize();
  if (desk.slide !== previewSlide || !previewSlide) desk.setSlide(previewSlide);
  desk.draw({ slideX: 0, joltX: 0, joltY: 0, lamp: 1, defocus: 0, film: STILL_FILM, ...look() });
  for (const cv of document.querySelectorAll('.film canvas')) {      // the frames before and after
    cv.width = desk.canvas.width; cv.height = desk.canvas.height;
    cv.getContext('2d').drawImage(desk.canvas, 0, 0);
  }
}

/* ---------- drawing the sheet ---------- */
const onLeft = i => i < 5;                        // the picture and the automatic change; the last one stands apart, over the sets
const place = i => onLeft(i) ? { x: 5, y: i < 4 ? 3.4 + i * 6.4 : 32.2 } : { x: 80.5, y: 3.4 + (i - 5) * 7.4 };
// From the text of a setting to its point in the drawing.
function leaderPath(i, tx, ty) {
  const { x, y } = place(i), ly = y + 1.05, from = i === 3 ? x + 21.2 : onLeft(i) ? x + 25.5 : x - 1.2, bend = onLeft(i) ? Math.min(from + 3, tx) : Math.max(from - 3, tx);
  return `${from},${ly} ${bend.toFixed(2)},${ly} ${tx.toFixed(2)},${ty.toFixed(2)}`;
}
function drawSheet() {
  const { svg, at } = drawProjector();
  const leaders = SETTINGS.map((s, i) => {
    const [tx, ty] = at[s.to] || [0, 0], ly = place(i).y + 1.05;
    // The changer's button stands behind the black wall: the line goes up over it, in white.
    if (s.to === 'changer') return `<path d="M28,${ly}H29.8" stroke="currentColor" stroke-width=".16"/><path d="M29.8,${ly}L${tx},${ty}" stroke="${WHITE}" stroke-width=".16"/><circle class="tip" cx="${tx}" cy="${ty}" r=".42" fill="${INK}"/>`;
    return `<g data-leader="${s.id}"><polyline points="${leaderPath(i, tx, ty)}" fill="none" stroke="currentColor" stroke-width=".16"/><circle cx="${tx}" cy="${ty}" r=".42" fill="currentColor"/></g>`;
  }).join('');
  document.querySelector('h1').innerHTML = drawTitle();
  $('drawing').innerHTML = svg + `<g pointer-events="none">${leaders}</g>`;
  $('settings').innerHTML = SETTINGS.map((s, i) => {
    const { x, y } = place(i);
    return `<button role="switch" data-set="${s.id}" style="left:${x}rem;top:${y}rem;width:${onLeft(i) ? 26 : 30}rem"></button>` + (i === 4 ? `<button id="reset" style="left:${x}rem;top:39.5rem;width:26rem"></button>` : '');
  }).join('');
  drawSettings();
}
function drawSettings() {
  for (const s of SETTINGS) {
    const b = document.querySelector(`[data-set="${s.id}"]`), on = !!inUse[s.id], at = inUse[s.id + 'At'], [name, text, whenOff = T.off] = T.set[s.id];
    b.classList.toggle('off', !on); b.setAttribute('aria-checked', on);
    b.innerHTML = `<b>${name}<i>${s.levels.map((_, i) => `<u class="${on && i < at ? 'on' : ''}"></u>`).join('')}</i></b><span>${!on ? whenOff : text.call ? text(s.levels[at - 1]) : text}</span>`;
  }
  const own = inUse !== FACTORY, [factory, mine, toOwn, toFactory] = T.sets;
  $('reset').innerHTML = `<b>${T.settings}</b><b class="sets"><em class="${own ? 'on' : ''}">${mine}</em><em class="${own ? '' : 'on'}">${factory}</em></b>`;
  $('reset').title = own ? toFactory : toOwn;
}
function changed() {
  inUse = settings.factory ? FACTORY : settings;
  drawSettings(); drawPreview(); tuneFan();
  api('settings', settings).catch(e => console.warn(e));
}
// A change to the factory set starts the person's own set from there.
function change(id, on, at) {
  if (settings.factory) settings = { ...settings, ...FACTORY, factory: 0 };
  settings[id] = on; settings[id + 'At'] = at;
  changed();
}
function toggle(id) { change(id, inUse[id] ? 0 : 1, inUse[id + 'At']); }
function turn(id, d) {
  const at = inUse[id + 'At'];
  if (!inUse[id]) { if (d > 0) change(id, 1, at); }
  else if (at + d < 1) change(id, 0, at);
  else if (at + d <= 5) change(id, 1, at + d);
}
function useFactory(yes) { settings.factory = yes ? 1 : 0; changed(); }

/* ---------- language ---------- */
function speak() {
  T = LANGUAGES[settings.lang] || LANGUAGES[0];
  document.documentElement.lang = T.code;
  $('lang').innerHTML = drawFlag(T.code);
  $('lang').title = `${T.language}: ${T.name}`; $('lang').setAttribute('aria-label', $('lang').title);
  drawButton($('quit'), 'power_off', T.quit);
  drawPick(); drawUpdate(); drawCast();
  for (const [id, text] of [['manual', T.settings], ['shelf', T.boxes], ['boxes', T.trays], ['tray', T.slides]]) $(id).setAttribute('aria-label', text);
  for (const [name, text] of [['lamp', T.light], ['change', T.changer]]) {
    const b = $('drawing').querySelector(`[data-button="${name}"]`);
    b.querySelector('title')?.remove();
    b.insertAdjacentHTML('afterbegin', `<title>${text}</title>`);
  }
  drawSettings();
}
function nextLanguage() {
  settings.lang = ((settings.lang || 0) + 1) % LANGUAGES.length;
  speak(); drawLibrary();
  api('settings', settings).catch(e => console.warn(e));
}

/* ---------- a newer version ---------- */
let newVersion = '';                             // its number, if there is one
function drawUpdate() {
  $('update').hidden = !newVersion; document.body.classList.toggle('update', !!newVersion);
  $('update').textContent = `${T.update} ${newVersion}`; $('update').title = T.updatePage;
}

/* ---------- moving around ---------- */
// The arrows only move: along the shelf, the two columns of settings and the buttons at the top, where the
// folder is above the left column and the rest above the right one. Enter acts on what they are on; a setting
// it opens for editing, and then ← and → change it.
let editing = null, column = null;                // `column`: where to go back to from the shelf or the top
const LEFT = ['dust', 'grain', 'scratches', 'edges', 'auto', 'reset'], RIGHT = ['warm', 'breathe', 'change', 'fan', 'clip'];
const stop = id => document.querySelector(`[data-set="${id}"]`) || $(id);
const stopId = el => el?.dataset?.set || el?.id;
const topRow = () => [...document.querySelectorAll('header button:not([hidden], :disabled)')];
const onStop = () => !!document.activeElement?.closest('header, #settings');
function toShelf() { document.activeElement?.blur(); legend(); }
function edit(id) {
  if (editing) stop(editing).classList.remove('editing');
  editing = id;
  if (id) stop(id).classList.add('editing');
  legend();
}
// The column above what is chosen on the shelf.
function columnAbove() {
  const r = document.querySelector(opened ? '.slide.sel' : '.car.sel .face')?.getBoundingClientRect(), x = r ? (r.left + r.right) / 2 / innerWidth : 0;
  return x < .45 ? LEFT : RIGHT;
}
function moveStop(dx, dy) {
  const el = document.activeElement, row = topRow(), i = row.indexOf(el);
  if (i >= 0) {
    if (dx) row[clamp(i + dx, 0, row.length - 1)].focus();
    else if (dy > 0) stop((i ? RIGHT : LEFT)[0]).focus();
    return;
  }
  const id = stopId(el), col = LEFT.includes(id) ? LEFT : RIGHT, n = col.indexOf(id);
  if (dy) { if (n + dy < 0) (col === LEFT ? row[0] : row.find(b => b.matches('#lang ~ *'))).focus(); else if (n + dy >= col.length) toShelf(); else stop(col[n + dy]).focus(); }
  else { const to = dx > 0 ? RIGHT : LEFT; stop(to[Math.min(n, to.length - 1)]).focus(); }
}
function legend() {
  const { act, esc, lamp: lampKey, turn } = padNames || { act: 'enter', esc: 'Esc', lamp: T.space, turn: 'L R' };
  const k = (keys, what, kind = '') => `<span class="${kind}">${keys.map(drawKey).join('')}${what}</span>`;
  // A gamepad has two ways to point: its left stick and its cross.
  const to = (...ways) => padNames ? [`stick-L-${ways.join('-')}`, `cross-${ways.join('-')}`] : ways;
  const sides = to('left', 'right'), arrows = to('left', 'up', 'down', 'right'), up = to('up').slice(-1);
  const turns = turn.split(' ').map((name, i) => padNames ? `shoulder-${'LR'[i]}-${name}` : name);
  const on = document.activeElement, go = cars.length ? T.lightUp : home ? T.change : T.choose, back = opened ? k([esc], T.pickSlide) : k([esc, esc], T.leave);
  const lamp = (what, ...also) => k([lampKey, ...also], what, 'go');      // always the first, and its key orange
  const [title, next, previous, focus] = T.lit, also = mouse => padNames || casting ? [] : [mouse];      // casting, a click is for the menu
  $('keys').innerHTML = (editing ? [k(sides, T.level), k([act, esc], T.done)]
    : on === $('quit') ? [lamp(go), k([act, esc], T.leave), k(arrows, T.move)]
    : onStop() ? [lamp(go), k(arrows, T.move), k([act], on.dataset.set ? T.edit : on.matches('nav .icon') ? on.title : T.press), back]
    : !cars.length ? [lamp(go, act), k(up, T.toSettings)]
    : opened ? [lamp(T.lightUp), k(sides, T.pickSlide), k([act], T.close), k(turns, T.turn), k(up, T.toSettings)]
    : [lamp(T.lightUp), k(sides, T.pickTray), k([act], T.open), k(turns, T.turn), k(up, T.toSettings)]).join('')
    + `<div><b>${title}</b>${k([...to('right'), ...also('mouse-right')], next)}${k([...to('left'), ...also('mouse-left')], previous)}${k([padNames ? 'stick-R-up-down' : 'mouse-wheel'], focus)}</div>`;
}
function light() {
  if (!cars.length) return pick();
  if (projecting()) return powerOff();
  if (casting) { if (state === 'off' || state === 'cooling') { toShelf(); stopSpin(); lampLit(); } return; }
  if (state !== 'off') return;
  photos = cars[car].photos;
  toShelf();
  stopSpin(); laid = null;
  renderer.setSlide(null);
  powerOn(opened ? slide + 1 : 1);
}
// Called when the lamp has gone out: the carrete is open at the slide that was on the wall.
function backToMenu(at) {
  if (!casting) { previewKey = '?'; opened = true; slide = at - 1; }
  showShelf();
  loadThumbs(cars[car]);
}
function moveCar(d) { const n = clamp(car + d, 0, cars.length - 1); if (n !== car) { car = n; slide = 0; moved(); } }
function moveSlide(d, show = moved) {
  let n = slide + d;
  if (n < 0 && car > 0) { car--; n = cars[car].photos.length - 1; }            // on to the neighbouring carrete
  else if (n >= cars[car].photos.length && car < cars.length - 1) { car++; n = 0; }
  slide = clamp(n, 0, cars[car].photos.length - 1);
  show();
}
// The ivory button: a short press brings the next slide, holding it goes back one.
const HOLD = .45;
let changing = false;
async function pressChange(d) {
  if (projecting()) return passSlide(d);
  if (changing || !cars.length || state !== 'off') return;
  const c = cars[car], n = slide + d, to = c.photos[n] || (d > 0 ? cars[car + 1]?.photos[0] : cars[car - 1]?.photos.at(-1));
  if (!to) return;
  changing = true;
  const fromFilm = isVideo(c.photos[slide]), toFilm = isVideo(to);
  try { await initSound(); } catch (e) { console.warn(e); }
  if (!(fromFilm && toFilm)) {
    const leaving = fromFilm ? null : slideOut();
    pullSlide(n);
    await sleep(TIMES.inStart);
    if (toFilm && buf.change) leaving?.stop();
    if (!toFilm && state === 'off') slideIn(fromFilm);
  }
  changing = false;
  if (state === 'off') { opened = true; moveSlide(d, showShelf); }      // the projector has sounded already
}
function pressed(e) {
  const b = e.button === 0 && e.target.closest('[data-button]'); if (!b || away()) return;
  b.classList.add('down');
  let held = false;
  const timer = b.dataset.button === 'change' && setTimeout(() => { held = true; pressChange(-1); }, HOLD * 1000);
  const release = up => {
    clearTimeout(timer); b.classList.remove('down');
    removeEventListener('pointerup', release); removeEventListener('pointercancel', release);
    if (held || up.type !== 'pointerup' || !b.contains(up.target)) return;
    toShelf();
    if (b.dataset.button === 'lamp') light(); else pressChange(1);
  };
  addEventListener('pointerup', release); addEventListener('pointercancel', release);
}
function menuKey(e) {
  const k = e.key, el = document.activeElement, act = k === 'Enter' && !e.repeat;
  if (e.altKey || e.ctrlKey || e.metaKey) return;
  if (quitting) return e.preventDefault();
  if (tvList.open) return tvKey(e);
  if (turnKey(e)) { if (!turnCast(turnKey(e))) turnLaid(turnKey(e)); return e.preventDefault(); }
  const dx = (k === 'ArrowRight') - (k === 'ArrowLeft'), dy = (k === 'ArrowDown') - (k === 'ArrowUp');
  if (k === ' ') { if (!e.repeat) light(); }
  else if (k === 'Escape') {
    if (e.repeat) ;
    else if (editing) edit(null);
    else if (el === $('quit')) el.click();
    else if (!opened) $('quit').focus();                // Esc twice closes the program
    else if (onStop()) toShelf();
    else { opened = false; moved(); }
  }
  else if (editing) { if (dx) turn(editing, dx); else if (act) edit(null); }
  else if (k === 'Tab') { if (onStop()) toShelf(); else stop((column || LEFT).at(-1)).focus(); }
  else if (onStop()) {
    if (dx || dy) moveStop(dx, dy);
    else if (act) { if (el.dataset.set) edit(el.dataset.set); else el.click(); }
    else if (k !== 'Enter') return;
  }
  else if (dy < 0) stop((column || columnAbove()).at(-1)).focus();
  else if (dy) { if (!e.repeat && cars.length) { opened = !opened; moved(); } }      // like Enter, to get around with one hand; the help keeps it quiet
  else if (!cars.length) { if (act) pick(); else return; }
  else if (k === 'Enter') { if (act) { opened = !opened; moved(); } }
  else {
    const go = opened ? moveSlide : moveCar;
    if (dx) go(dx);
    else if (k === 'PageUp') moveCar(opened ? -1 : -8);
    else if (k === 'PageDown') moveCar(opened ? 1 : 8);
    else if (k === 'Home') { if (opened) { slide = 0; moved(); } else moveCar(-cars.length); }
    else if (k === 'End') { if (opened) { slide = cars[car].photos.length - 1; moved(); } else moveCar(cars.length); }
    else if (k === 'Backspace' && opened) { opened = false; moved(); }
    else return;
    column = null;
  }
  e.preventDefault();
}
addEventListener('focusin', e => {
  const id = stopId(e.target);
  column = [LEFT, RIGHT].find(c => c.includes(id)) || column;
  if (editing && editing !== id) edit(null); else legend();
});
addEventListener('focusout', () => { if (editing) edit(null); });

async function pick() {
  if ($('pick').disabled) return;
  $('pick').disabled = true;
  try { const lib = await api('pick', { title: T.dialog }); if (lib.home) { await lampOut(); trayDrawn = -1; thumbs.clear(); setLibrary(lib); toShelf(); } }
  catch (e) { $('home').textContent = T.noFolder + e.message; }
  $('pick').disabled = false;
}
$('lang').onclick = e => { nextLanguage(); if (e.detail) toShelf(); };      // the keyboard stays on it
$('pick').onclick = pick;
$('update').onclick = () => api('update', {}).catch(e => { console.warn(e); $('update').textContent = 'github.com/anhdres/carrete'; });
$('quit').onclick = quit;
$('drawing').onpointerdown = pressed;
$('settings').onclick = e => {
  const b = e.target.closest('button'); if (!b) return;
  if (b.id === 'reset') return useFactory(!settings.factory);
  const dot = e.target.closest('u'), s = b.dataset.set;
  if (!dot) return toggle(s);
  const n = [...dot.parentNode.children].indexOf(dot) + 1;     // a click on a dot sets that level
  change(s, 1, n);
};
$('boxes').onclick = e => {
  const g = [...e.target.closest('.box:not(.open)')?.querySelectorAll('.car') || []].pop() || e.target.closest('.car'); if (!g) return;      // a closed box: its first carrete
  toShelf();
  if (+g.dataset.car === car) opened = true; else { car = +g.dataset.car; slide = 0; }
  moved();
};
$('tray').onclick = e => {
  const d = e.target.closest('.slide'); if (!d) return;
  toShelf();
  if (+d.dataset.slide === slide && e.detail > 1 && !projecting()) return light();
  slide = +d.dataset.slide; moved();
};
$('shelf').addEventListener('wheel', e => { const d = MAC ? notches(e) : Math.sign(e.deltaY || e.deltaX); if (!d) return; if (opened) moveSlide(d); else if (cars.length) moveCar(d); }, { passive: true });

(async () => {
  drawSheet();
  try { renderer = desk = new Renderer($('screen')); }
  catch (e) { $('home').textContent = T.noDrawing + e.message; $('pick').disabled = true; return; }
  const init = await api('init');
  screens = init.monitors; setFull(init.full);
  if (init.settings?.v === 2) settings = { ...settings, ...init.settings };
  if (Object.keys(FACTORY).every(k => settings[k] === FACTORY[k])) settings.factory = 1;   // nothing of their own yet
  inUse = settings.factory ? FACTORY : settings;
  speak();
  await document.fonts.ready;
  setLibrary(init.library);
  requestAnimationFrame(frame);
  initSound().then(fanOn).catch(e => console.warn(e));      // it is heard from the start, also in the menu
  setInterval(() => api('init').catch(() => {}), 60000);
  setInterval(countScreens, 3000);
  api('update').then(v => { newVersion = v; drawUpdate(); }).catch(e => console.warn(e));
  if (init.autostart && cars.length) light();
  for (const begin = now(); cars.length && !previewSlide && now() - begin < .5;) await sleep(.03);      // with the first slide on the light table
})().finally(() => document.body.classList.add('open'));

// Everything goes to black, and then the program closes. The Mac's Command and Q and Windows' Alt and F4 come here too.
let quitting = false;
async function quit() {
  if (quitting) return;
  quitting = true;
  if (on) powerOff();
  document.body.classList.remove('open');
  out?.gain.setTargetAtTime(0, ac.currentTime, .13);
  await sleep(.55);
  casting?.screen?.close();
  api('quit', {});
}
