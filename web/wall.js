'use strict';
/* ---------- projecting on another screen ---------- */
// With two screens, the slides go to the other one, in a window of their own, and the menu stays on this one in the
// dark, as when casting (cast.js). The window is only a canvas (wall.html): this page draws on it. The program
// puts it on its screen when it opens (shell_windows.go, shell_darwin.go).
let screens = 1, wallOpening = false;

async function startWall() {
  if (casting || wallOpening || quitting) return;
  wallOpening = true;
  const w = open('wall.html', 'wall', 'popup');
  let canvas = null;
  try {
    for (const begin = now(); !canvas; await sleep(.03)) {
      if (!w || w.closed || now() - begin > 10) throw new Error('the window for the other screen does not open');
      if (w.document?.readyState === 'complete') canvas = w.document.getElementById('wall');
    }
    await lampOut();
    const c = { screen: w, wall: new Renderer(canvas), askedAt: 0 };
    renderer = c.wall; casting = c;
    listenToWall(c);
    document.body.classList.add('dark');
  } catch (e) {
    console.warn(e);
    w?.close();
    wallOpening = false;
    return api('monitor', { do: 'whole' });      // at least the whole program goes there
  }
  wallOpening = false;
  drawCast(); toShelf();
  if (cars.length) light();
}
function listenToWall(c) {
  const w = c.screen;
  // That screen sets the pace of its own pictures.
  const picture = () => {
    if (casting !== c) return;
    w.requestAnimationFrame(picture);
    c.askedAt = now();
    project();
  };
  w.requestAnimationFrame(picture);
  w.addEventListener('resize', () => { c.wall.resize(); c.dark = false; lastDraw = 0; });
  // The keyboard and the mouse do the same there, if someone clicks on it.
  w.addEventListener('keydown', e => {
    e.preventDefault();
    const { key, code, repeat, altKey, ctrlKey, metaKey } = e;
    (document.activeElement || document.body).dispatchEvent(new KeyboardEvent('keydown', { key, code, repeat, altKey, ctrlKey, metaKey, bubbles: true, cancelable: true }));
  });
  w.addEventListener('mousedown', e => {
    e.preventDefault();
    if (!projecting()) return;
    if (e.button === 2 || (MAC && e.ctrlKey)) passSlide(1); else if (e.button === 0) passSlide(-1);
  });
  w.addEventListener('wheel', e => { if (on) turnFocus(MAC ? -notches(e) : e.deltaY < 0 ? 1 : -1); }, { passive: true });
  w.addEventListener('contextmenu', e => e.preventDefault());
}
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
}
addEventListener('pagehide', () => casting?.screen?.close());

/* ---------- its button, and the list that hangs from it while it projects ---------- */
function drawWallButton() {
  const b = $('monitor');
  b.hidden = !casting?.screen && (screens < 2 || !!casting);
  b.classList.toggle('live', !!casting?.screen);
  b.title = casting?.screen ? T.wall.on : T.wall.button;
}
const wallButtons = () => [['swap', T.wall.swap], ...(screens > 2 ? [['next', T.wall.next]] : []), ['stop', T.wall.stop]];
function wallChoice(id) {
  if (id !== 'stop') return api('monitor', { do: id }).catch(e => console.warn(e));
  closeTVs();
  endWall();
}
$('monitor').onclick = () => { if (!casting) startWall(); else if (tvList.open) closeTVs(); else openTVs(); };
// A projector can be plugged in, or out, at any time.
async function countScreens() {
  const n = await api('screens').catch(() => screens);
  if (n === screens) return;
  screens = n;
  if (screens < 2 && casting?.screen) endWall(); else drawCast();
}
