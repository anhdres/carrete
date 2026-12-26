'use strict';
const $ = id => document.getElementById(id);
const api = async (path, body) => {
  const r = await fetch('api/' + path, body === undefined ? {} : { method: 'POST', body: JSON.stringify(body) });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
};
const clamp = (x, a = 0, b = 1) => Math.min(b, Math.max(a, x));
// In the Mac's version the page runs on WebKit. What goes wrong in it is written to the program's log.
const MAC = /Macintosh.*AppleWebKit/.test(navigator.userAgent) && !/Chrome/.test(navigator.userAgent);
if (MAC) {
  const report = (...what) => fetch('api/log', { method: 'POST', body: what.map(w => w?.stack ? `${w} ${w.stack}` : String(w)).join(' ') }).catch(() => {});
  const warn = console.warn;
  console.warn = (...what) => { warn.apply(console, what); report(...what); };
  addEventListener('error', e => report(e.message, e.filename, e.lineno));
  addEventListener('unhandledrejection', e => report('unhandled', e.reason));
  // There a click does not leave the keyboard on a button, and a file dropped on the window would take its place.
  addEventListener('mousedown', e => { const b = e.target.closest?.('button'); if (b) { e.preventDefault(); b.focus(); } });
  for (const kind of ['dragover', 'drop']) addEventListener(kind, e => e.preventDefault());
}
const smooth = x => { x = clamp(x); return x * x * (3 - 2 * x); };

// Slide change, in seconds, measured on a real Rollei: the slide leaves to the left, the wall stays
// dark while the magazine steps, and the next one comes in from the left.
// The sounds in tools/make_sounds.py follow the same times.
const TIMES = { out: .225, inStart: .83, travel: .16, settle: .35 };

// The settings live in menu.js. `photos` is the carrete in the projector: [{name, index}].
// `renderer` draws the projection: on the wall, which is the screen, or on a television (cast.js) or on another screen (wall.js). `desk` draws the menu's preview.
let photos = [], renderer, desk, casting = null, on = false, busy = false, queued = 0, pos = 0, focus = 0, sessionId = 0;
let filmLook = null, state = 'off', stateAt = 0, landedAt = 0, popAt = Infinity, autoAt = Infinity, focusShown = 0, lastDraw = 0;
const now = () => performance.now() / 1000;
const away = () => state !== 'off' && !casting;   // the projection covers the menu
const projecting = () => on && !!casting;         // it is on a television or on another screen, and the menu goes with it
// Left alone out of focus, the picture slowly comes back by itself: someone may have turned the lens by mistake.
const REFOCUS = { after: 3, takes: 1 };
let focusAt = 0, focusLeft = 0;                  // when the lens was last turned, and where it was left

/* ---------- photos ---------- */
// Position 0 is the empty gate, 1..n are the photos, n+1 is the empty gate again.
const cache = new Map();
const isVideo = photo => /\.(mp4|m4v|mov|webm|mkv)$/i.test(photo.name);
const source = photo => `api/photo?i=${photo.index}&v=${photo.version || 0}`;
// Draws a picture w wide and h high after some quarter turns to the right.
function drawTurned(g, picture, w, h, quarters) {
  const [a, b] = quarters & 1 ? [h, w] : [w, h];
  g.setTransform(1, 0, 0, 1, w / 2, h / 2); g.rotate(quarters * Math.PI / 2);
  g.drawImage(picture, -a / 2, -b / 2, a, b);
}
function upright(bmp, quarters) {
  if (!quarters) return bmp;
  const c = quarters & 1 ? new OffscreenCanvas(bmp.height, bmp.width) : new OffscreenCanvas(bmp.width, bmp.height);
  drawTurned(c.getContext('2d'), bmp, c.width, c.height, quarters);
  bmp.close();
  return c.transferToImageBitmap();
}
function dispose(s) {
  if (!s) return;
  if (s.film) { s.video.pause(); s.video.removeAttribute('src'); s.video.load(); s.video.remove(); }
  else if (s.bitmap) s.bitmap.close();
}
function load(i) {
  if (i < 1 || i > photos.length) return Promise.resolve(null);
  if (!cache.has(i)) cache.set(i, decode(i).catch(e => { console.warn(photos[i - 1]?.name, e); return 'bad'; }));
  return cache.get(i);
}
// A clip gets the 8mm treatment. Its picture passes through a small canvas: 8mm is soft anyway.
async function openVideo(photo) {
  const video = document.createElement('video');
  video.preload = 'auto'; video.playsInline = true;
  video.src = source(photo);
  try {
    if (MAC) await wake(video); else await new Promise((ok, no) => {
      video.onloadeddata = ok;
      video.onerror = () => no(new Error(video.error?.message || 'video'));
      setTimeout(() => no(new Error('el video no carga')), 10000);
    });
    if (!video.videoWidth) throw new Error('sin imagen');
  } catch (e) { video.removeAttribute('src'); video.load(); video.remove(); throw e; }
  const k = Math.min(1, 1280 / Math.max(video.videoWidth, video.videoHeight)), quarters = photo.turned || 0;
  const w = Math.round(video.videoWidth * k), h = Math.round(video.videoHeight * k);
  const canvas = quarters & 1 ? new OffscreenCanvas(h, w) : new OffscreenCanvas(w, h);
  const slide = { film: true, video, bitmap: canvas, name: photo.name, g: canvas.getContext('2d'), quarters };
  drawTurned(slide.g, video, canvas.width, canvas.height, quarters);
  return slide;
}
// WebKit may keep a clip waiting until it is on the page, or until it has run for a moment, and may say that
// it is ready before there is a picture to draw. So it goes on the page, where it cannot be seen, and is
// nudged if it takes long.
const describe = v => `at ${v.currentTime} of ${v.duration}, ready ${v.readyState}, network ${v.networkState}, ${v.videoWidth}x${v.videoHeight}, ${v.paused ? 'paused' : 'running'}${v.muted ? ', muted' : ''}${v.error ? `, error ${v.error.code} ${v.error.message}` : ''}`;
async function wake(video) {
  video.style.cssText = 'position:fixed;left:0;top:0;width:2px;height:2px;opacity:.01;pointer-events:none;z-index:-1';
  document.body.append(video);
  const g = new OffscreenCanvas(1, 1).getContext('2d'), start = now();
  const picture = () => { g.drawImage(video, 0, 0, 1, 1); return g.getImageData(0, 0, 1, 1).data[3] > 0; };
  let nudged = 0;
  while (!(video.readyState >= 2 && video.videoWidth && picture())) {
    const t = now() - start;
    if (video.error || t > 10) throw new Error('clip not ready: ' + describe(video));
    if (t > 1.5 * (nudged + 1) && nudged < 3) {
      nudged++;
      video.muted = true;
      video.play().catch(() => {});
      await sleep(.4);
      video.pause();
    }
    await sleep(.03);
  }
  if (nudged) { video.muted = false; video.currentTime = 0; console.warn('clip nudged', nudged, describe(video)); }
}
// Starts a clip in WebKit, without sound if that is the only way. What counts is that it moves, not what play() answers.
async function start(video, name) {
  const mine = film, from = video.currentTime;
  for (const muted of [false, false, true]) {
    let refused = null;
    video.muted = muted;
    video.play().catch(e => { refused = e; });
    for (const begin = now(); now() - begin < (refused ? .3 : 4);) {
      await sleep(.03);
      if (film !== mine) return;
      if (video.ended || (!video.paused && video.currentTime > from + .02)) {
        if (muted || refused) console.warn(name, 'runs, but', String(refused), describe(video));
        return;
      }
    }
    console.warn(name, 'does not run:', String(refused), describe(video));
  }
  throw new Error('the clip does not start');
}
function fadeVoice(video, to, seconds) {
  const from = video.volume, begin = now(), run = video.fade = {};
  const tick = () => {
    if (video.fade !== run) return;
    const k = clamp((now() - begin) / seconds);
    video.volume = clamp(from + (to - from) * k);
    if (k < 1) setTimeout(tick, 20);
  };
  tick();
}
// For a television the voice of a clip has to wait like the rest of the sounds. As it cannot be held back in WebKit,
// another player of the same clip, which nobody sees, runs `lag` behind.
let voiceLead = .08;                             // what a player takes to begin to sound: measured each time, for the next one
async function lateVoice(mine) {
  const { video, name } = mine.slide, voice = document.createElement('audio');
  video.volume = 0;
  voice.preload = 'auto'; voice.volume = 0; voice.src = video.src;
  let started = false, moved = 0, measured = false;
  const late = lag, stop = () => { voice.pause(); voice.removeAttribute('src'); voice.load(); };
  while (film === mine) {
    const off = video.currentTime - late - voice.currentTime;      // how far behind its place it is
    if (voice.error) { console.warn(name, 'no late voice', describe(voice)); fadeVoice(video, Math.min(1, clipLevel()), .15); return stop(); }     // better early than never
    if (!started && voice.readyState >= 3 && !video.paused && video.currentTime > late - voiceLead) {
      started = true; moved = now();
      const to = video.currentTime - late + voiceLead;
      if (to > .1) voice.currentTime = to;
      voice.play().then(() => fadeVoice(voice, Math.min(1, clipLevel()), .15), e => { console.warn(name, 'late voice', e); });
    } else if (started && !measured && !voice.paused && voice.currentTime > .3 && now() - moved > .5) {
      measured = true;
      voiceLead = clamp(voiceLead + off, 0, .3);
    } else if (measured && !voice.seeking && !voice.ended && now() - moved > .8) {
      // A little off, it hurries or slows down a little; more than that, it jumps.
      if (Math.abs(off) > .2) { moved = now(); voice.currentTime = Math.max(0, video.currentTime - late); }
      else voice.playbackRate = Math.abs(off) > .03 ? 1 + clamp(off, -.04, .04) : 1;
    }
    await sleep(.05);
  }
  await sleep(late);
  fadeVoice(voice, 0, .2);
  await sleep(.25);
  stop();
}
// How large a slide may have to be. A window can be made larger while the slide is in it.
function room() {
  if (casting?.tv || !(casting ? casting.apart : framed())) return renderer.canvas;
  const { screen, devicePixelRatio: d } = casting?.screen || window, { width, height } = renderer.canvas;
  return { width: Math.max(width, screen.width * d), height: Math.max(height, screen.height * d) };
}
async function decode(i) {
  if (isVideo(photos[i - 1])) return openVideo(photos[i - 1]);
  const r = await fetch(source(photos[i - 1])), quarters = photos[i - 1].turned || 0;
  if (!r.ok) throw new Error(await r.text());
  let bmp = await createImageBitmap(await r.blob());
  const [hw, hh] = renderer.fit(quarters & 1 ? bmp.height / bmp.width : bmp.width / bmp.height, room());
  const k = Math.min(2 * hw / (quarters & 1 ? bmp.height : bmp.width), renderer.maxTex / Math.max(bmp.width, bmp.height));
  if (k < 1) {
    const small = await createImageBitmap(bmp, { resizeWidth: Math.max(1, Math.round(bmp.width * k)), resizeHeight: Math.max(1, Math.round(bmp.height * k)), resizeQuality: 'high' });
    bmp.close(); bmp = small;
  }
  bmp = upright(bmp, quarters);
  const q = Math.min(1, 1600 / Math.max(hw * 2, hh * 2));
  return { bitmap: bmp, name: photos[i - 1].name, dirt: makeSlideDirt(photos[i - 1].name, Math.max(2, Math.round(hw * 2 * q)), Math.max(2, Math.round(hh * 2 * q))) };
}
function emptyCache() { for (const p of cache.values()) p.then(dispose); cache.clear(); }
function keepNear(i) {
  for (const [k, p] of cache) if (Math.abs(k - i) > 2) { cache.delete(k); p.then(dispose); }
  load(i + 1); load(i - 1);
}

/* ---------- sound ---------- */
let ac, out, fan, buf = {}, soundReady;            // `out`: where every sound goes, on its way to the speakers
// The program lets sound start by itself; a plain browser waits for a key or a click.
function initSound() {
  ac?.resume();
  return soundReady ||= (async () => {
    ac = new AudioContext({ latencyHint: 'interactive', sampleRate: 48000 });
    out = ac.createGain(); holdSound(0);
    const names = await api('sounds');
    await Promise.all(names.map(async n => {
      try { buf[n] = await ac.decodeAudioData(await (await fetch('api/sound?n=' + n)).arrayBuffer()); } catch (e) { console.warn('sonido', n, e); }
    }));
  })();
}
// Lets everything be heard `late` seconds after its moment, for a television that shows the picture later. The old way
// to the speakers fades out as the new one starts to sound, so that the fan has no gap.
let heard = null, lag = 0;
function holdSound(late) {
  lag = late;
  const delay = ac.createDelay(1), gain = ac.createGain(), at = ac.currentTime + late, old = heard;
  delay.delayTime.value = late;
  gain.gain.setValueAtTime(0, at); gain.gain.linearRampToValueAtTime(1, at + .05);
  out.connect(delay).connect(gain).connect(ac.destination);
  heard = { delay, gain };
  if (!old) return;
  old.gain.gain.setValueAtTime(1, at); old.gain.gain.linearRampToValueAtTime(0, at + .05);
  setTimeout(() => { out.disconnect(old.delay); old.gain.disconnect(); }, late * 1000 + 300);
}
for (const kind of ['keydown', 'pointerdown']) addEventListener(kind, () => { if (ac?.state === 'suspended' || ac?.state === 'interrupted') ac.resume(); }, true);
const fanLevel = () => level('fan') ** 1.7 * .43;  // faint by default, a little under the noise of the film
// The noises of the mechanism: slides going in and out, and the switch.
function play(name, gain = 1, from = 0, rate = 1) {
  if (!buf[name]) return;
  const s = ac.createBufferSource(), g = ac.createGain();
  s.buffer = buf[name]; s.playbackRate.value = rate; g.gain.value = gain * level('change');
  s.connect(g).connect(out); s.start(0, from);
  return s;
}
// Five changes recorded from a real projector, each in two halves; both halves come from the same one.
// Each time it is one of the three that have waited longest, so none is heard again soon.
const takes = [1, 2, 3, 4, 5].sort(() => Math.random() - .5);
let take = 1;
const newTake = () => { [take] = takes.splice(Math.floor(Math.random() * 3), 1); takes.push(take); };
// `buf.change` is the user's own recording, of both halves in one.
const slideOut = () => { newTake(); return ac ? play(buf.change ? 'change' : 'out' + take) : null; };
function slideIn(alone) {                        // alone: no slide went out before it
  if (!ac) return;
  if (alone) newTake();
  if (!buf.change) play('in' + take); else if (alone) play('change', 1, TIMES.inStart);
}
function fanOn() {
  if (!buf.fan || fan) return;
  const s = ac.createBufferSource(), g = ac.createGain(), t = ac.currentTime;
  s.buffer = buf.fan; s.loop = true;
  s.playbackRate.setValueAtTime(.35, t); s.playbackRate.setTargetAtTime(1, t, .55);
  g.gain.setValueAtTime(0, t); g.gain.setTargetAtTime(fanLevel(), t, .5);
  s.connect(g).connect(out); s.start();
  fan = { s, g };
}
function tuneFan() { fan?.g.gain.setTargetAtTime(fanLevel(), ac.currentTime, .15); }

/* ---------- 8mm film ---------- */
const FPS = 18, VEIL = .176;                     // seconds the light takes to fog the end of a clip
let film = null;                                 // the clip that is running
const clipLevel = () => level('clip');
const motorLevel = () => level('fan') ** 1.7 * 1.1;
// spliced: this clip follows another one, whose motor is already running.
function startFilm(slide, spliced = false, motor = null, from = 0) {
  const { video } = slide;
  film = { slide, frame: -1, seed: 0, x: 0, y: 0, lines: [-1, -1, -1], flicker: 1, drift: 0, leak: Math.random(), spliced, motor, leaving: false, veilAt: Infinity };
  video.currentTime = from;
  if (MAC && lag) lateVoice(film); else if (MAC) fadeVoice(video, Math.min(1, clipLevel()), .15);     // there the clip sounds by itself, outside the mixer
  if (ac) {
    if (!slide.gain && !MAC) {
      slide.gain = ac.createGain();
      ac.createMediaElementSource(video).connect(slide.gain).connect(out);
    }
    const t = ac.currentTime;
    if (slide.gain) { slide.gain.gain.cancelScheduledValues(t); slide.gain.gain.setValueAtTime(0, t); slide.gain.gain.setTargetAtTime(clipLevel(), t, .08); }
    if (buf.film && !motor) {
      const s = ac.createBufferSource(), g = ac.createGain();
      s.buffer = buf.film; s.loop = true;
      s.playbackRate.setValueAtTime(.5, t); s.playbackRate.setTargetAtTime(1, t, .12);
      g.gain.setValueAtTime(0, t); g.gain.setTargetAtTime(motorLevel(), t, .08);
      s.connect(g).connect(out); s.start();
      film.motor = { s, g };
    }
  }
  const mine = film;
  video.onended = () => {
    if (film !== mine || mine.leaving) return;
    if (MAC && !mine.again && video.currentTime < video.duration - 1) {      // not the end yet
      mine.again = true; console.warn(slide.name, 'ended early', describe(video));
      return video.play().catch(advance);
    }
    advance();
  };
  (MAC ? start(video, slide.name) : video.play()).catch(e => { console.warn(slide.name, e); if (film === mine) advance(); });
}
function stopFilm(keepMotor) {
  if (!film) return;
  const { slide, motor } = film; film = null;
  slide.video.onended = null;
  if (MAC) fadeVoice(slide.video, 0, .2);
  if (ac) {
    const t = ac.currentTime;
    slide.gain?.gain.setTargetAtTime(0, t, .05);
    if (motor && !keepMotor) { motor.s.playbackRate.setTargetAtTime(.3, t, .2); motor.g.gain.setTargetAtTime(0, t, .12); motor.s.stop(t + 1.2); }
  }
  setTimeout(() => { if (film?.slide !== slide) slide.video.pause(); }, 250);
  return motor;
}
// Moves the film on by one picture when it is time; every picture sits and glows a little differently.
function advanceFilm(t) {
  const n = Math.floor(t * FPS);
  if (n === film.frame) return false;
  film.frame = n;
  const { g, bitmap, video, quarters } = film.slide, r = Math.random;
  drawTurned(g, video, bitmap.width, bitmap.height, quarters);
  renderer.filmFrame(bitmap);
  film.seed = r() * 100;
  film.x = film.x * .7 + (r() - .5) * .0012;
  film.y = film.y * .45 + (r() - .5) * .0032 + (r() < .012 ? .012 : 0);   // now and then a perforation slips
  film.drift = clamp(film.drift + (r() - .5) * .02, -.05, .05);
  film.flicker = 1 + film.drift + (r() - .5) * .075;
  const left = video.duration - video.currentTime;
  if (left < VEIL && !busy && photos[pos] && isVideo(photos[pos])) advance();   // photos[pos] is the next one
  film.lines = film.lines.map(x => x < 0 ? (r() < .012 ? .06 + r() * .88 : -1) : (r() < .02 ? -1 : x + (r() - .5) * .0008));
  return true;
}

/* ---------- the projector ---------- */
const look = () => ({ warm: level('warm'), dirt: level('dust'), scratches: level('scratches'), edges: level('edges'), grain: level('grain') });
const sleep = s => new Promise(r => setTimeout(r, s * 1000));
function enter(name) { state = name; stateAt = now(); }

// Lights the lamp. From the first slide the wall stays white until the next press, as in real life;
// further in, the projector goes to that slide by itself.
let wanted = 0;                                  // the slide chosen with the mouse in the middle of a change
let startedAt = 1;                               // where to return if the lamp goes out before that slide is in
async function powerOn(first = 1) {
  if (on || !photos.length) return;
  on = true; busy = true; queued = 0; pos = 0; focus = 0; startedAt = first;
  const id = ++sessionId;
  document.body.classList.add('showing');
  renderer.resize(); renderer.setSlide(null);
  enter('dark');
  try { await initSound(); } catch (e) { console.warn(e); }
  if (id !== sessionId) return;
  if (ac) { play('switch'); fanOn(); }
  load(first); load(first + 1);
  await sleep(.5);
  if (id !== sessionId) return;
  enter('lamp');
  popAt = Infinity; landedAt = -9;
  await sleep(.7);
  if (id !== sessionId) return;
  ready();
  if (first > 1) step(first);
}
function powerOff() {
  if (!on) return;
  on = false; ++sessionId; autoAt = Infinity; wanted = 0;
  document.body.classList.remove('lit', 'shut');
  stopFilm();
  if (ac) play('switch');
  enter('cooling');
  const id = sessionId, at = turning?.at;
  turning = null;
  setTimeout(async () => {
    await writing();
    if (id !== sessionId) return;
    enter('off'); document.body.classList.remove('showing');
    emptyCache();
    backToMenu(clamp(at || pos || startedAt, 1, photos.length));
  }, 900);
}
function ready() {
  busy = false;
  autoAt = level('auto') && pos <= photos.length && !film ? now() + level('auto') : Infinity;
  keepNear(pos);
  if (queued) { const d = queued; queued = wanted = 0; step(d); }
  else if (wanted) { const to = wanted; wanted = 0; if (to !== pos) step(to - pos); }
}
const advance = () => { if (casting) passOn(); else step(1); };      // on its own
async function step(dir, empty = false) {
  if (!on) return;
  if (busy) { queued = dir; return; }
  // dir is 1 or -1, or further when lighting up in the middle of a carrete, or 0 for a clip that was turned.
  // empty: nothing comes in.
  let to = pos + dir;
  dir = Math.sign(dir);
  if (to < 0 || to > photos.length + 1) return;
  busy = true; autoAt = Infinity;
  const id = sessionId;
  let next = empty ? null : load(to);
  if (film && !empty && photos[to - 1] && isVideo(photos[to - 1])) {
    // Two clips in a row are one reel: the film runs on, fogged for a moment at the splice.
    film.leaving = true;
    let clip = await next, at = to;
    while (clip === 'bad' && dir && photos[at + dir - 1] && isVideo(photos[at + dir - 1])) { at += dir; clip = await load(at); }
    if (id !== sessionId) return;
    if (clip && clip.film) {
      film.veilAt = now();
      await sleep(VEIL);
      if (id !== sessionId) return;
      const from = dir ? 0 : film.slide.video.currentTime, motor = stopFilm(true);
      renderer.setSlide(clip); pos = at;
      if (casting) slideArrived();
      enter('film'); startFilm(clip, true, motor, from);
      await sleep(TIMES.settle);
      if (id === sessionId) ready();
      return;
    }
    if (!dir) { film.leaving = false; cache.set(to, Promise.resolve(film.slide)); return ready(); }   // it goes on as it was
  }
  // Each slide is heard going out and coming in; a clip leaves in silence, its motor winding down.
  const fromFilm = !!film;
  const leaving = fromFilm ? null : slideOut();
  enter(film ? 'filmout' : 'out');
  if (casting) slideLeaves(to);
  stopFilm();
  await sleep(TIMES.inStart);
  let slide = await next;
  while (slide === 'bad') { to += dir; slide = await load(to); }   // skip unreadable files
  if (id !== sessionId) return;
  startedAt = 1;
  to = clamp(to, 0, photos.length + 1);
  renderer.setSlide(slide);
  pos = to;
  if (casting) slideArrived();
  if (slide && slide.film) {
    if (buf.change) leaving?.stop();                  // no slide comes in: leave out the rest of the recording
    if (ac) play('switch', .7);
    enter('film'); landedAt = -9; popAt = Infinity;
    startFilm(slide);
    await sleep(TIMES.settle);
    if (id === sessionId) ready();
    return;
  }
  slideIn(fromFilm);
  enter('in');
  landedAt = stateAt + TIMES.travel;
  popAt = slide && level('breathe') && Math.random() < .35 ? landedAt + 3 + Math.random() * 3 : Infinity;
  await sleep(TIMES.settle);
  if (id === sessionId) ready();
}

/* ---------- turning a photo that went in the wrong way ---------- */
// The turn is written in the file, as if the slide had been put right in its carrete. A file that cannot
// hold it stays turned until the program closes: `turned` is what is left to turn on the screen.
let writes = Promise.resolve(), turning = null;
function turnPhoto(photo, quarters) {
  writes = writes.then(async () => {
    const all = ((photo.turned || 0) + quarters) & 3;
    let held = !all;
    try { held ||= await api('turn', { photo: photo.index, quarters: all }); } catch (e) { console.warn(photo.name, e); }
    photo.turned = held ? 0 : all;
    photo.version = (photo.version || 0) + 1;
    thumbs.delete(photo.index);
  });
}
async function writing() { let w; do { w = writes; await w; } while (w !== writes); }
// The projector goes back to the slide before and brings this one again, the right way up. A clip has no
// slide to take out: its film fogs for a moment and goes on, turned.
async function turnShown(quarters) {
  if (!on) return;
  if (turning) { turning.again = true; return turnPhoto(turning.photo, quarters); }
  const at = pos, photo = photos[at - 1], id = sessionId;
  if (busy || !photo) return;
  const mine = turning = { photo, at, again: true, then: 0 }, clip = isVideo(photo);
  turnPhoto(photo, quarters);
  while (mine.again && id === sessionId && pos === at && !busy) {
    if (!clip) await step(-1, at > 1 && isVideo(photos[at - 2]));
    autoAt = Infinity;
    await writing();
    mine.again = false;
    if (id !== sessionId || busy || (clip && pos !== at)) break;
    const old = cache.get(at);
    cache.delete(at);
    await step(at - pos);
    old?.then(s => setTimeout(() => { if (!film || film.slide !== s) dispose(s); }, clip ? 300 : 0));
  }
  if (turning !== mine) return;
  turning = null;
  if (mine.then) step(mine.then);
}
const go = d => { if (turning) turning.then = d; else step(d); };
const turnKey = e => e.repeat || e.altKey || e.ctrlKey || e.metaKey ? 0 : e.code === 'KeyR' ? 1 : e.code === 'KeyL' ? -1 : 0;

let drawnAt = 0, askedAt = 0;                    // when the last picture was drawn, and when the browser last asked for one
function frame() {
  requestAnimationFrame(frame);
  askedAt = now();
  nextPicture();
}
function nextPicture() {
  if (!casting?.screen) project();
  if (casting) { drawMotes(); if (casting.screen) tendWall(); else sendPicture(); }
  drawnAt = now();
}
function project() {
  if (state === 'off') return;
  const t = now(), dt = t - stateAt;
  const newPicture = film && state !== 'cooling' && advanceFilm(t);
  if (state === 'film' && !newPicture) return;
  const back = clamp((t - focusAt - REFOCUS.after) / REFOCUS.takes);
  if (focus && back) focus = focusLeft * (1 - smooth(back));
  const moving = state !== 'still' || Math.abs(focusShown - focus) > .002 || t - landedAt < 2.5 || (t > popAt && t < popAt + 3);
  if (!moving && t - lastDraw < .045) return;     // a resting slide needs few frames
  focusShown += (focus - focusShown) * (1 - Math.exp(-(t - lastDraw) * 9));
  lastDraw = t;

  const s = { slideX: 0, joltX: 0, joltY: 0, lamp: 1, defocus: Math.abs(focusShown), ...look() };
  if (state === 'dark') s.lamp = 0;
  if (state === 'lamp') { s.lamp = 1 - Math.exp(-dt * 7); if (dt > 1.5) state = 'still'; }
  if (state === 'cooling') s.lamp = Math.exp(-dt * 6);
  if (renderer.slide?.film) {
    s.film = filmLook = film || filmLook;
    s.lamp *= filmLook.flicker;
    s.defocus += .10;
  }
  if (state === 'film' && film) {
    if (!film.spliced) s.lamp *= smooth(dt / .12);
    const clearing = film.spliced ? Math.exp(-Math.max(0, dt - .048) * 5.25) : .75 * Math.exp(-Math.max(0, dt - .06) * 4.2);
    s.veil = Math.max(clearing, smooth((t - film.veilAt) / VEIL));
    if (s.veil < .02) s.veil = 0;
  }
  if (state === 'filmout') s.lamp *= 1 - smooth(dt / .12);
  if (state === 'out') {
    s.slideX = -1.06 * clamp(dt / TIMES.out) ** 1.15;
    const j = Math.exp(-dt * 30) * .0012;
    s.joltY = j * Math.sin(dt * 190);
  }
  if (state === 'in') {
    s.slideX = -1.06 * (1 - clamp(dt / TIMES.travel)) ** 1.25;
    if (dt > TIMES.travel + 1.2) state = 'still';
  }
  const since = t - landedAt;
  if ((state === 'in' || state === 'still') && since > 0 && since < 2.5) {
    // The slide bounces against its stop, then the focus settles.
    s.slideX -= .006 * Math.exp(-since * 16) * Math.abs(Math.sin(since * 42));
    s.joltX = .0022 * Math.exp(-since * 13) * Math.sin(since * 120);
    s.joltY = .0016 * Math.exp(-since * 11) * Math.sin(since * 95);
  }
  if (renderer.slide) {
    if (state === 'in' || (state === 'still' && since < 2.5)) s.defocus += .14 * (since < 0 ? 1 : Math.exp(-since * 2.6));
    // Heat makes the film pop out of focus for a moment.
    const p = t - popAt;
    if (p > 0 && p < 3) s.defocus += .22 * smooth(p / .25) * (1 - smooth((p - .5) / 1.8)) * level('breathe');
  }
  if (state !== 'dark') s.lamp *= 1 + .004 * Math.sin(t * 7.1) * Math.sin(t * 2.3);
  renderer.draw(s);
  if (t > autoAt) advance();
}

/* ---------- controls ---------- */
addEventListener('keydown', e => {
  if (fullKey(e)) { if (!e.repeat) toggleFull(); return e.preventDefault(); }
  if (e.key === 'F5' || (e.ctrlKey && 'rpfRPF'.includes(e.key))) return e.preventDefault();
  if (!away()) return menuKey(e);
  const k = e.key;
  if (['ArrowRight', 'Enter', 'PageDown'].includes(k)) { if (!e.repeat) go(1); }
  else if (['ArrowLeft', 'PageUp', 'Backspace'].includes(k)) { if (!e.repeat) go(-1); }
  else if (k === 'ArrowUp') turnFocus(1);
  else if (k === 'ArrowDown') turnFocus(-1);
  else if (k === ' ' || k === 'Escape') { if (!e.repeat) powerOff(); }
  else if (turnKey(e)) turnShown(turnKey(e));
  else return;
  e.preventDefault();
});
const turnFocus = n => { focus = focusLeft = clamp(focus + n * .06, -1, 1); focusAt = now(); };
addEventListener('mousedown', e => {
  if (!on || casting) return;
  e.preventDefault();
  if (e.button === 2 || (MAC && e.ctrlKey)) go(1); else if (e.button === 0) go(-1);
});
// A Mac sends a turn of the wheel, or a swipe, as a run of small steps: the first one counts at once, and then one every so often.
const run = { at: -1, way: 0, sum: 0 };
function notches(e) {
  const d = e.deltaY || e.deltaX, way = Math.sign(d), t = now();
  if (!way) return 0;
  const fresh = t - run.at > .2 || way !== run.way;
  run.at = t; run.way = way;
  if (fresh) { run.sum = 0; return way; }
  run.sum += Math.abs(d);
  const n = Math.floor(run.sum / 60);
  run.sum -= n * 60;
  return way * Math.min(n, 3);
}
addEventListener('wheel', e => { if (on && !(casting && e.target.closest('#shelf'))) turnFocus(MAC ? -notches(e) : e.deltaY < 0 ? 1 : -1); }, { passive: true });
addEventListener('contextmenu', e => e.preventDefault());
addEventListener('resize', () => { desk.resize(); lastDraw = 0; if (!away()) preview(); });
