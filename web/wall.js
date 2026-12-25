'use strict';
/* ---------- projecting on another screen ---------- */
// With two screens, the slides go to the other one, in a window of their own, and the menu stays on this one in the
// dark, as when casting (cast.js). The window is only a canvas (wall.html): this page draws on it. The program
// puts it on its screen when it opens (shell_windows.go, shell_darwin.go).
// The same window can also stand apart, with a frame, on any screen: to share it in a video call, or to record it, while
// the menu stays in another one. `screens` is 0 where the windows are not the program's own, as in a browser.
let screens = 1, wallOpening = false, full = true;

const framed = () => !full;                      // the menu is in a window with a frame, not all over its screen
function setFull(yes) { full = yes; document.body.classList.toggle('framed', !yes); }
// `how` is explained in main.go.
async function arrange(how) {
  try { setFull(await api('monitor', { do: how, title: T.apart.title })); } catch (e) { console.warn(e); }
  drawCast();
}
const fullKey = e => screens > 0 && (e.key === 'F11' || (MAC && e.metaKey && e.ctrlKey && e.code === 'KeyF'));
const toggleFull = () => arrange(full ? 'window' : 'full');

async function startWall(apart = false) {
  if (casting || wallOpening || quitting) return;
  wallOpening = true;
  if (apart) await arrange('apart');             // before the window opens, for the program to know what it is for
  const w = open('wall.html', 'wall', 'popup,width=960,height=540');
  let canvas = null;
  try {
    for (const begin = now(); !canvas; await sleep(.03)) {
      if (!w || w.closed || now() - begin > 10) throw new Error('the window for the other screen does not open');
      if (w.document?.readyState === 'complete') canvas = w.document.getElementById('wall');
    }
    await lampOut();
    const c = { screen: w, apart, wall: new Renderer(canvas), askedAt: 0, pictures: 0 };
    renderer = c.wall; casting = c;
    listenToWall(c);
    document.body.classList.add('dark');
  } catch (e) {
    console.warn(e); wallNote(e);
    w?.close();
    wallOpening = false;
    return arrange(apart ? 'together' : 'whole');      // at least the whole program goes there
  }
  wallOpening = false;
  drawCast(); toShelf();
  if (cars.length) light();
  checkWall(casting);
}

/* ---------- whether the picture gets there ---------- */
const wallNote = (...what) => fetch('api/log', { method: 'POST', body: 'other screen: ' + what.join(' ') }).catch(() => {});
// Some computers leave the other window black although this page draws on it. So the program looks at the screen, and if
// a bright picture is not there it wakes the window, and then draws in another way: here, and copied there.
async function checkWall(c) {
  const w = c.screen, info = c.wall.gl.getExtension('WEBGL_debug_renderer_info');
  wallNote(w.innerWidth, w.innerHeight, w.devicePixelRatio, w.document.visibilityState, 'canvas', c.wall.canvas.width, c.wall.canvas.height, info ? c.wall.gl.getParameter(info.UNMASKED_RENDERER_WEBGL) : '');
  const ways = [() => api('wall', { wake: true }), () => copyWall(c)], pixel = new OffscreenCanvas(5, 5).getContext('2d', { willReadFrequently: true });
  for (let tries = 0; tries < 200; tries++) {
    await sleep(1);
    if (casting !== c || c.ending) return;
    if (!on || busy || !['still', 'film'].includes(state) || !c.wall.slide) continue;
    const pictures = c.pictures;
    lastDraw = 0; if (film) film.frame = -1;
    project();
    pixel.drawImage(c.wall.canvas, c.wall.canvas.width * .25, c.wall.canvas.height * .25, c.wall.canvas.width * .5, c.wall.canvas.height * .5, 0, 0, 5, 5);
    const data = pixel.getImageData(0, 0, 5, 5).data;
    let drawn = 0;
    for (let i = 0; i < data.length; i += 4) drawn += Math.max(data[i], data[i + 1], data[i + 2]) / 25;
    await sleep(.2);
    const seen = await api('wall', { wake: false }).catch(() => -1);
    wallNote('drawn', Math.round(drawn), 'seen', seen, 'pictures asked for there', pictures, w.document.visibilityState, 'size', w.innerWidth, w.innerHeight, c.copy ? 'copied' : 'direct', 'lost', c.wall.gl.isContextLost());
    if (seen < 0 ? !c.apart : drawn > 40 && seen > drawn / 4) return;
    if (seen < 0 || drawn <= 40 || state === 'out') continue;             // too dark to tell, or another window is in front of it
    const way = ways.shift();
    if (!way) return;
    await way();
  }
}
// The slide is drawn on a canvas of this page, and each picture is copied to a simple one there.
function copyWall(c) {
  const old = c.wall, there = c.screen.document.createElement('canvas');
  const fit = () => {
    const d = c.screen.devicePixelRatio || 1;
    there.width = c.wall.canvas.width = Math.max(1, Math.round(c.screen.innerWidth * d));
    there.height = c.wall.canvas.height = Math.max(1, Math.round(c.screen.innerHeight * d));
  };
  const wall = new Renderer(new OffscreenCanvas(old.canvas.width, old.canvas.height)), g = there.getContext('2d', { alpha: false }), draw = wall.draw;
  wall.draw = function (s) { draw.call(this, s); g.drawImage(this.canvas, 0, 0); };
  wall.setSlide(old.slide);
  old.canvas.replaceWith(there);
  c.wall = renderer = wall; c.copy = true; c.dark = false; lastDraw = 0;
  fit();
  c.screen.addEventListener('resize', fit);
  old.gl.getExtension('WEBGL_lose_context')?.loseContext();
}
function listenToWall(c) {
  const w = c.screen;
  // That screen sets the pace of its own pictures.
  const picture = () => {
    if (casting !== c) return;
    w.requestAnimationFrame(picture);
    c.askedAt = now(); c.pictures++;
    project();
  };
  w.requestAnimationFrame(picture);
  w.addEventListener('resize', () => { c.wall.resize(); c.dark = false; lastDraw = 0; });
  // The keyboard and the mouse do the same there, if someone clicks on it.
  w.addEventListener('keydown', e => {
    e.preventDefault();
    if (c.apart && fullKey(e)) { if (!e.repeat) arrange('wallfull'); return; }
    const { key, code, repeat, altKey, ctrlKey, metaKey } = e;
    (document.activeElement || document.body).dispatchEvent(new KeyboardEvent('keydown', { key, code, repeat, altKey, ctrlKey, metaKey, bubbles: true, cancelable: true }));
  });
  w.addEventListener('mousedown', e => {
    e.preventDefault();
    if (!projecting() || (c.apart && now() - c.focusedAt < .3)) return;      // the click that brings the window to the front does nothing else
    if (e.button === 2 || (MAC && e.ctrlKey)) passSlide(1); else if (e.button === 0) passSlide(-1);
  });
  w.addEventListener('wheel', e => { if (on) turnFocus(MAC ? -notches(e) : e.deltaY < 0 ? 1 : -1); }, { passive: true });
  w.addEventListener('contextmenu', e => e.preventDefault());
  c.focusedAt = 0;
  w.addEventListener('focus', () => { c.focusedAt = now(); });
  hideCursor(w, () => c.apart);
}
// In a window with a frame the mouse has to be seen, but not while it rests.
function hideCursor(w, when) {
  let timer = 0;
  const { classList } = w.document.body;
  classList.add('resting');
  w.addEventListener('mousemove', () => {
    clearTimeout(timer);
    classList.toggle('resting', !when());
    timer = setTimeout(() => classList.add('resting'), 2000);
  });
}
hideCursor(window, framed);
// Called after each picture of this screen.
function tendWall() {
  const c = casting;
  if (c.screen.closed) return endWall();
  if (now() - c.askedAt > .1) project();           // the other screen is not asking for pictures
  if (state !== 'off') c.dark = false;
  else if (!c.dark) { c.dark = true; c.wall.setSlide(null); c.wall.draw({ slideX: 0, joltX: 0, joltY: 0, lamp: 0, defocus: 0, ...look() }); }
}
async function endWall() {
  const c = casting;
  if (!c?.screen || c.ending) return;
  c.ending = true;
  await lampOut();
  casting = null; renderer = desk;
  document.body.classList.remove('dark');
  c.wall.gl.getExtension('WEBGL_lose_context')?.loseContext();
  c.screen.close();
  if (tvList.open) { tvList.open = false; $('tvs').hidden = true; }
  drawCast(); showShelf();
  if (c.apart) arrange('together');
}
addEventListener('pagehide', () => casting?.screen?.close());

/* ---------- the buttons, and the list that hangs from it while it projects ---------- */
const covering = () => !!casting?.screen && !casting.apart;      // it fills another screen
function drawWallButtons() {
  const there = covering(), apart = !!casting?.apart;
  $('monitor').hidden = !there && screens < 2;
  $('split').hidden = $('full').hidden = !screens;
  $('monitor').disabled = $('split').disabled = !!casting?.tv;
  drawButton($('monitor'), 'display_add', there ? T.wall.on : T.wall.button, there);
  drawButton($('split'), 'tv_displays', apart ? T.apart.on : T.apart.button, apart);
  drawButton($('full'), full ? 'fullscreen_exit' : 'fullscreen', T.full[full ? 1 : 0]);
}
const wallButtons = () => [['swap', T.wall.swap], ...(screens > 2 ? [['next', T.wall.next]] : []), ['stop', T.wall.stop]];
function wallChoice(id) {
  if (id !== 'stop') return arrange(id);
  closeTVs();
  endWall();
}
// With the projection up already, each of the two buttons only takes it to its own place: the lamp stays lit.
function moveWall(apart) { casting.apart = apart; arrange(apart ? 'apart' : 'other'); }
$('split').onclick = () => { if (!casting) startWall(true); else if (casting.apart) endWall(); else moveWall(true); };
$('full').onclick = toggleFull;
$('monitor').onclick = () => { if (!casting) startWall(); else if (casting.apart) moveWall(false); else if (tvList.open) closeTVs(); else openTVs(); };
// A projector can be plugged in, or out, at any time.
async function countScreens() {
  const n = await api('screens').catch(() => screens);
  if (n === screens) return;
  screens = n;
  if (screens < 2 && covering()) endWall(); else drawCast();
}
