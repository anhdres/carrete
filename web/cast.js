'use strict';
/* ---------- casting to a television ---------- */
// The projection is drawn apart, in the size of the television, and compressed here with its sound; the program
// sends it (cast.go). The menu stays on this screen, in the dark, and goes with what is on the wall.
const TV = { width: 1920, height: 1080, fps: 30 };
const canCast = () => !!(window.VideoEncoder && window.AudioEncoder && window.AudioWorkletNode && !MAC);

/* ---------- the menu while it projects on a television or on another screen ---------- */
// The wall goes with the menu: what is chosen there is what is projected, with the carrete open or not. The lamp only
// shows it or hides it. `live` is what is in the projector and `asked` what it was last sent for, which is not the same
// if that file cannot be read. `bare`: there is nothing in it.
const live = { car: 0, slide: 0, bare: false, asked: '' };
const chosen = () => `${car}/${slide}`;
async function lampLit() {
  if (on || !cars.length) return;
  on = busy = true; queued = wanted = focus = 0; landedAt = -9; popAt = Infinity;
  const id = ++sessionId;
  if (photos !== cars[car].photos) { emptyCache(); photos = cars[car].photos; }
  Object.assign(live, { car, slide, bare: false, swapped: false, asked: chosen() });
  pos = slide + 1;
  document.body.classList.add('lit', 'shut');
  renderer.resize();
  enter('dark');
  try { await initSound(); } catch (e) { console.warn(e); }
  if (id !== sessionId) return;
  if (ac) { play('switch'); fanOn(); }
  let s = await load(pos);
  while (s === 'bad') s = await load(++pos);
  if (id !== sessionId) return;
  renderer.setSlide(s);
  slideArrived();
  if (s?.film) { enter('film'); startFilm(s); } else enter('lamp');
  await sleep(.3);
  if (id !== sessionId) return;
  ready();
  follow();
}
// Brings what is chosen in the menu, one change at a time. Whatever was only passed over meanwhile is left out.
let following = 0;
async function follow() {
  if (following === sessionId) return;
  const id = following = sessionId;
  while (id === sessionId && projecting() && chosen() !== live.asked) {
    if (busy || turning) await sleep(.03); else await bring();
  }
  if (following === id) following = 0;
}
async function bring() {
  live.asked = chosen();
  if (car === live.car) { if (slide + 1 !== pos) await step(slide + 1 - pos); return; }
  const before = [...cache.values()];
  cache.clear();
  photos = cars[car].photos;
  Object.assign(live, { car, slide, swapped: true });
  pos = slide;
  await step(1);
  for (const p of before) p.then(dispose);
}
function slideLeaves(to) {
  const next = photos[to - 1];
  document.body.classList.add('shut');
  if (!(film && next && isVideo(next)) && !mech.pulled) pullSlide(live.swapped ? -1 : to - 1);
}
function slideArrived() {
  document.body.classList.remove('shut');
  live.bare = !photos[pos - 1]; live.swapped = false;
  if (live.bare) return;
  live.slide = pos - 1;
  syncProjector(true);
  // It went past a file that cannot be read: the menu goes along, unless it is somewhere else by now.
  if (!turning && live.asked === chosen() && slide !== live.slide) { slide = live.slide; live.asked = chosen(); showShelf(); }
  else preview();
}
function passSlide(d) { opened = true; moveSlide(d); }
// On its own, by the clock or at the end of a clip. With the carrete closed, or after the last slide, it stays.
function passOn() {
  const before = chosen();
  if (before !== live.asked) return;             // it is on its way to another one
  if (opened) moveSlide(1);
  if (before !== chosen()) return;
  if (film) { film.slide.video.currentTime = 0; film.slide.video.play().catch(e => console.warn(e)); }
  autoAt = level('auto') && !film ? now() + level('auto') : Infinity;
}
// R and L turn what is projected.
function turnCast(quarters) {
  if (!projecting()) return false;
  if (!live.bare) turnShown(quarters).then(writing).then(() => { preview(); if (trayDrawn === live.car) loadThumbs(cars[live.car]); });
  return true;
}
async function lampOut() {
  if (on) powerOff();
  while (state !== 'off') await sleep(.05);
}

/* ---------- specks of dust in the light ---------- */
// Each one drifts inside the cone: `u` along it, from the lens to where the light ends, and `v` across, from -1 to 1.
const motes = { list: [], light: 0, at: 0 };
function drawMotes() {
  const cv = $('motes'), t = now(), dt = Math.min(t - motes.at, .1);
  if (dt < .03) return;                          // some 30 times a second are enough
  motes.at = t;
  const lit = !on ? 0 : document.body.classList.contains('shut') ? .1 : 1;
  motes.light += (lit - motes.light) * Math.min(1, dt * (lit < motes.light ? 14 : 7));
  if (motes.light < .01) { if (cv.width > 1) cv.width = cv.height = 1; return; }
  const { cone: [a, b, c, d] } = motes.shape ||= beamShape(MAGAZINE.v), side = Math.min(a[0], d[0]), top = Math.min(a[1], b[1], c[1], d[1]);
  const wide = Math.max(b[0], c[0]) - side, high = Math.max(b[1], c[1]) - top;
  const rem = parseFloat(getComputedStyle(document.documentElement).fontSize), k = rem * devicePixelRatio, w = Math.round(wide * k), h = Math.round(high * k);
  if (cv.width !== w || cv.height !== h) { cv.width = w; cv.height = h; Object.assign(cv.style, { left: side + 'rem', top: top + 'rem', width: wide + 'rem', height: high + 'rem' }); }
  const speck = motes.speck ||= (() => {
    const s = new OffscreenCanvas(64, 64), g = s.getContext('2d'), r = g.createRadialGradient(32, 32, 0, 32, 32, 32);
    r.addColorStop(0, '#fffaf0'); r.addColorStop(.35, '#fff6e6e0'); r.addColorStop(1, '#ffe9c000');
    g.fillStyle = r; g.fillRect(0, 0, 64, 64);
    return s;
  })();
  if (!motes.list.length) for (let i = 0; i < 90; i++) motes.list.push({ u: Math.random() ** 1.3, v: Math.random() * 2 - 1, near: Math.random() ** 3, phase: Math.random() * 99, along: (Math.random() - .4) * .012, across: (Math.random() - .5) * .05 });
  const g = cv.getContext('2d'), still = matchMedia('(prefers-reduced-motion: reduce)').matches;
  g.clearRect(0, 0, w, h);
  for (const m of motes.list) {
    // The warm air carries them slowly, in curls; the ones nearest to the eye look larger, softer and faster.
    if (!still) {
      m.u += dt * (1 + m.near) * (m.along + .012 * Math.sin(t * .31 + m.phase));
      m.v += dt * (1 + m.near) * (m.across + .07 * Math.sin(t * .47 + m.phase * 1.7)) / (.4 + m.u);
    }
    if (m.u < 0 || m.u > 1) m.u = m.u < 0 ? 1 : 0;
    if (Math.abs(m.v) > 1) m.v = -Math.sign(m.v);
    const at = i => { const p = a[i] + (b[i] - a[i]) * m.u, q = d[i] + (c[i] - d[i]) * m.u; return (p + q) / 2 + (p - q) / 2 * m.v; };
    const glint = .75 + .25 * Math.sin(t * (.6 + m.phase % 1) + m.phase), size = (.2 + .5 * m.near) * k;
    g.globalAlpha = motes.light * glint * (1 - .55 * m.near) * Math.min(1, m.u * 9) * (1 - m.u) ** .8 * (1 - m.v ** 4);
    g.drawImage(speck, (at(0) - side) * k - size, (at(1) - top) * k - size, 2 * size, 2 * size);
  }
}

/* ---------- picture and sound ---------- */
const pictureCodec = { vp8: { codec: 'vp8' }, h264: { codec: 'avc1.640028', avc: { format: 'annexb' }, hardwareAcceleration: 'prefer-hardware' } };
// The usual kind of bitrate saves up while a slide rests, and then floods the network with the next film.
const encoding = (name, size, bitrate) => ({ ...pictureCodec[name], width: size.width, height: size.height, bitrate, framerate: TV.fps, latencyMode: 'realtime', bitrateMode: 'constant' });
// Every television takes VP8, but the processor has to compress it. If this one is slow and the graphics card can do H.264, that goes first.
let codecs = null;
async function chooseCodecs() {
  if (codecs) return codecs;
  const can = async name => (await VideoEncoder.isConfigSupported(encoding(name, TV, 6e6)).catch(() => 0)).supported;
  const [vp8, h264] = await Promise.all([can('vp8'), can('h264')]);
  let each = Infinity;
  if (vp8) {
    const c = new OffscreenCanvas(TV.width, TV.height), g = c.getContext('2d'), n = 14;
    let begin = 0, done = 0, failed = false;
    const e = new VideoEncoder({ output: () => { done++; }, error: () => { failed = true; } });
    e.configure(encoding('vp8', TV, 6e6));
    for (let i = 0; i < n && !failed; i++) {
      for (let k = 0; k < 60; k++) { g.fillStyle = `hsl(${(i * 7 + k * 31) % 360} 60% 50%)`; g.fillRect((k * 197 + i * 40) % TV.width, k * 131 % TV.height, 260, 190); }
      if (i === 4) { await e.flush().catch(() => {}); begin = now(); }     // the first ones warm it up
      const f = new VideoFrame(c, { timestamp: i * 1e6 / TV.fps });
      e.encode(f); f.close();
    }
    await e.flush().catch(() => { failed = true; });
    if (!failed) { each = (now() - begin) / (n - 4) * 1000; e.close(); }
  }
  const list = [vp8 && 'vp8', h264 && 'h264'].filter(Boolean);
  if (each > 22) list.reverse();
  codecs = { list, each };
  return codecs;
}

async function startCast(tv) {
  const { list, each } = await chooseCodecs();
  let first = null, why = null;
  for (const video of list) {
    try { first = await api('cast/start', { id: tv.id, video }); first.video = video; break; }
    catch (e) { why = e; console.warn(tv.name, video, e); if (!/take|refused/.test(e.message)) break; }
  }
  if (!first) throw why || new Error('no codec');
  try {
    await initSound();
    await (startCast.tap ||= ac.audioWorklet.addModule('cast-sound.js'));
    await lampOut();
    const c = { tv, name: first.video, size: { ...TV }, bitrate: first.bitrate, out: [], live: true, fresh: true, nextAt: 0, sentAt: 0, seen: 0, sent: 0, since: now(), key: true, askedAt: 0, soundAt: Infinity, moments: [] };
    const failed = e => { console.warn(e); note(String(e)); endCast(T.cast.lost); };
    c.picture = new VideoEncoder({ output: chunk => post(c, chunk.type === 'key' ? 2 : 1, chunk, chunk.timestamp / 1000), error: failed });
    c.picture.configure(encoding(c.name, c.size, c.bitrate));
    // One piece in, one out. The encoder's own moments ignore the pieces that a busy computer leaves out.
    c.sound = new AudioEncoder({ output: chunk => post(c, 0, chunk, c.moments.shift() + c.soundAt), error: failed });
    c.sound.configure({ codec: 'opus', sampleRate: 48000, numberOfChannels: 2, bitrate: 160000, opus: { frameDuration: 10000 } });
    c.tap = new AudioWorkletNode(ac, 'tap', { channelCount: 2, channelCountMode: 'explicit', outputChannelCount: [2] });
    c.tap.port.onmessage = e => takeSound(c, e.data);
    c.wall = new Renderer(new OffscreenCanvas(c.size.width, c.size.height), true);
    const draw = c.wall.draw;
    c.wall.draw = function (s) { draw.call(this, s); c.fresh = true; };
    if (ac.state !== 'running') await ac.resume();
    c.tap.connect(ac.destination);
    // The projector is this computer, so it makes all the noise. The television only gets silence, to keep it company.
    // It shows each picture after the delay agreed with it and what its panel takes; the speakers are late by themselves.
    holdSound(Math.max(0, first.delay / 1000 + .06 - (ac.outputLatency || ac.baseLatency || 0)));
    renderer = c.wall; casting = c;
    document.body.classList.add('dark');
    note(`${c.name}, ${each.toFixed(1)} ms a picture, sound at ${ac.sampleRate}, ${navigator.hardwareConcurrency} threads`);
  } catch (e) { api('cast/stop', {}).catch(() => {}); throw e; }
}
const note = text => fetch('api/cast/note', { method: 'POST', body: text }).catch(() => {});

// Called after each picture is drawn. A wall that rests is sent only now and then: the television keeps showing it.
function sendPicture() {
  const c = casting, t = performance.now();
  if (state !== 'off') c.dark = false;
  else if (!c.dark) { c.dark = true; c.wall.setSlide(null); c.wall.draw({ slideX: 0, joltX: 0, joltY: 0, lamp: 0, defocus: 0, ...look() }); }
  if (!c.live || t < c.nextAt || (!c.fresh && t - c.sentAt < 200)) return;
  c.nextAt = Math.max(c.nextAt + 1000 / TV.fps, t - 20);
  if (!c.hold) c.seen++;
  if (now() - c.since > 5) keepUp(c);
  if (c.hold || c.picture.encodeQueueSize > 1) return;
  const keyFrame = c.key && t - c.askedAt > 500;
  if (keyFrame) { c.askedAt = t; c.key = false; }
  const f = new VideoFrame(c.wall.canvas, { timestamp: Math.round(t * 1000) });
  c.picture.encode(f, { keyFrame }); f.close();
  c.fresh = false; c.sentAt = t; c.sent++;
}
// A computer that cannot compress so many pictures of this size, or a network that is too slow for them, gets smaller
// ones. They grow again when the network recovers.
function keepUp(c) {
  const rate = c.sent / (now() - c.since), small = c.size.width < TV.width;
  if (c.seen > 100 && c.sent < c.seen * .6 && !small) { c.slow = true; resizePicture(c, 2 / 3, `${rate.toFixed(1)} pictures a second are too few`); }
  else if (c.bitrate < 2.5e6 && !small) resizePicture(c, 2 / 3, 'the network is slow');
  else if (c.bitrate > 5e6 && small && !c.slow && now() - c.resized > 20) resizePicture(c, 1, 'the network is good again');
  c.seen = c.sent = 0; c.since = now();
}
function resizePicture(c, k, why) {
  c.size = { width: Math.round(TV.width * k / 2) * 2, height: Math.round(TV.height * k / 2) * 2 };
  note(`${why}, on to ${c.size.width}x${c.size.height}`);
  Object.assign(c.wall.canvas, c.size);
  c.picture.configure(encoding(c.name, c.size, c.bitrate));
  c.key = true; c.askedAt = 0; c.dark = false; c.resized = now(); lastDraw = 0;
}
function takeSound(c, { sound, end }) {
  if (casting !== c || !c.live) return;
  // From the clock of the sound to the one of the page. Messages can only be late, so the earliest of the last second
  // tells. It drifts slowly, and jumps when the computer was too busy to make sound for a moment.
  c.apart = [...(c.apart || []).slice(-99), performance.now() - end / 48];
  const apart = Math.min(...c.apart);
  c.soundAt = Math.abs(apart - c.soundAt) < 35 ? c.soundAt + (apart - c.soundAt) * .02 : apart;
  if (c.sound.encodeQueueSize < 50) {
    const piece = new AudioData({ format: 'f32-planar', sampleRate: 48000, numberOfFrames: 480, numberOfChannels: 2, timestamp: Math.round((end - 480) / 48 * 1000), data: sound });
    c.moments.push((end - 480) / 48);
    c.sound.encode(piece); piece.close();
  }
  if (now() - askedAt > .4 && now() - drawnAt > .03) nextPicture();    // the window is behind another one: the sound marks the time
}

// Pieces go to the program in order, all that there are each time: kind, three empty bytes, length, moment and content.
function post(c, kind, chunk, at) {
  if (!c.live) return;
  const b = new Uint8Array(16 + chunk.byteLength), v = new DataView(b.buffer);
  v.setUint8(0, kind); v.setUint32(4, chunk.byteLength, true); v.setFloat64(8, at * 1000, true);
  chunk.copyTo(b.subarray(16));
  c.out.push(b);
  if (!c.posting) deliver(c);
}
async function deliver(c) {
  c.posting = true;
  while (c.out.length && c.live) {
    let answer;
    try {
      const r = await fetch('api/cast/media', { method: 'POST', body: new Blob(c.out.splice(0)) });
      if (!r.ok) throw new Error(await r.text());
      answer = await r.json();
    } catch (e) { console.warn(e); answer = { live: false }; }
    if (!answer.live) { if (c.live) endCast(T.cast.lost); break; }
    c.hold = answer.hold; c.key ||= answer.key;
    if (Math.abs(answer.bitrate / c.bitrate - 1) > .05 && c.picture.state === 'configured') {
      c.bitrate = answer.bitrate;
      c.picture.configure(encoding(c.name, c.size, c.bitrate));
    }
  }
  c.posting = false;
}

// `why`: what to tell, if nobody asked for the end.
async function endCast(why = '') {
  const c = casting;
  if (!c || c.ending) return;
  c.ending = true;
  if (on) powerOff();
  if (!why) await sleep(.6);                     // the lamp goes out on the television too
  c.live = false;
  api('cast/stop', {}).catch(() => {});
  holdSound(0);
  c.tap.port.onmessage = null; c.tap.disconnect();
  for (const e of [c.picture, c.sound]) if (e.state !== 'closed') e.close();
  while (state !== 'off') await sleep(.05);
  casting = null; renderer = desk;
  document.body.classList.remove('dark');
  c.wall.gl.getExtension('WEBGL_lose_context')?.loseContext();
  drawCast(); showShelf();
  if (why) openTVs(why(c.tv.name));
}

/* ---------- the button and its list ---------- */
const tvList = { open: false, found: [], message: '', searching: false, connecting: '' };
function drawCast() {
  const b = $('cast');
  b.hidden = !canCast() || !!casting?.screen;
  b.innerHTML = drawTV(); b.classList.toggle('live', !!casting);
  b.title = casting?.tv ? T.cast.on(casting.tv.name) : T.cast.button; b.setAttribute('aria-label', b.title);
  drawWallButton();
  if (tvList.open) drawTVs();
}
function drawTVs() {
  const { found, message, connecting } = tvList, at = document.activeElement?.dataset?.tv;
  const text = casting?.screen ? T.wall.on : casting ? T.cast.on(casting.tv.name) : connecting ? T.cast.connecting(connecting) : message || (found.length ? T.cast.choose : tvList.asked ? T.cast.none : T.cast.searching);
  const buttons = casting?.screen ? wallButtons() : casting ? [['stop', T.cast.stop]] : connecting ? [] : found.map((t, i) => [i, t.name]);
  $('tvs').setAttribute('aria-label', listButton().title);
  $('tvs').innerHTML = `<p>${esc(text)}</p>${buttons.map(([id, name]) => `<button data-tv="${id}">${esc(name)}</button>`).join('')}`;
  $('tvs').hidden = !tvList.open;
  ($('tvs').querySelector(`[data-tv="${at}"]`) || $('tvs').querySelector('button'))?.focus();
}
const listButton = () => $(casting?.screen ? 'monitor' : 'cast');      // the one that the list hangs from
function openTVs(message = '') {
  Object.assign(tvList, { open: true, message, asked: false });
  listButton().focus();
  drawTVs(); legend();
  if (!casting) searchTVs();
}
function closeTVs() {
  if (tvList.connecting) return;
  tvList.open = false; $('tvs').hidden = true;
  listButton().focus(); legend();
}
async function searchTVs() {
  if (tvList.searching) return;
  tvList.searching = true;
  while (tvList.open && !casting && !tvList.connecting) {
    const list = await api('cast/find').catch(e => { console.warn(e); return []; });
    // One that misses a question is still there.
    for (const t of list) { const i = tvList.found.findIndex(f => f.id === t.id); if (i < 0) tvList.found.push(t); else tvList.found[i] = t; }
    tvList.asked = true;
    if (tvList.open && !casting && !tvList.connecting) drawTVs();
    await sleep(2);
  }
  tvList.searching = false;
}
async function chooseTV(id) {
  if (tvList.connecting) return;
  if (casting?.screen) return wallChoice(id);
  if (id === 'stop') { closeTVs(); return endCast(); }
  const tv = tvList.found[id];
  tvList.connecting = tv.name; tvList.message = '';
  drawTVs(); legend();
  let failed = false;
  try { await startCast(tv); } catch (e) { console.warn(tv.name, e); failed = true; }
  tvList.connecting = '';
  if (failed) return openTVs(T.cast.failed(tv.name));
  closeTVs(); drawCast(); toShelf();
  if (cars.length) light();
}
function tvKey(e) {
  const list = [...$('tvs').querySelectorAll('button')], i = list.indexOf(document.activeElement);
  const d = ['ArrowDown', 'ArrowRight'].includes(e.key) - ['ArrowUp', 'ArrowLeft'].includes(e.key);
  if (d) { if (i + d < 0) closeTVs(); else list[Math.min(i + d, list.length - 1)]?.focus(); }
  else if (e.key === 'Enter') { if (!e.repeat) list[i]?.click(); }
  else if (e.key === 'Escape' || e.key === 'Tab') closeTVs();
  e.preventDefault();
}
$('cast').onclick = () => { if (tvList.open) closeTVs(); else openTVs(); };
$('tvs').onclick = e => { const b = e.target.closest('button'); if (b) chooseTV(b.dataset.tv); };
addEventListener('pointerdown', e => { if (tvList.open && !e.target.closest('#tvs, #cast, #monitor')) closeTVs(); }, true);
