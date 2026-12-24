'use strict';
/* ---------- the carrete in the drawing of the projector ---------- */
// It holds as many slides as the chosen carrete, and the current one is in the projector: its place is empty.
// To change it the arm pulls it out, the carrete moves one notch along the channel and the arm pushes the next one in.
const mech = { slot: 0, push: 1, pulled: false, drawn: '', count: 0 };   // slot: place at the arm; push: 1 is in the projector, 0 in the carrete
let mechRun = 0;

// Called when the menu shows another slide or carrete.
// While it projects on a television it does not follow the menu but the slides themselves.
function syncProjector(arrived = false) {
  if (projecting() && !arrived) return;
  const c = cars[arrived ? live.car : car], kinds = c ? c.photos.map(p => isVideo(p) ? 'f' : 's').join('') : 's'.repeat(TRAY);
  const at = arrived ? live.slide : c ? (opened || casting ? slide : 0) : 15, other = kinds !== mech.drawn;
  if (other) { mech.drawn = kinds; mech.count = kinds.length; $('magazine').innerHTML = drawMagazine(kinds); }
  const back = document.querySelector('#magazine .gone');
  if (back) { back.classList.remove('gone'); back.firstChild.removeAttribute('transform'); }
  $('magazine').querySelector(`[data-slot="${at}"]`).classList.add('gone');
  if (mech.pulled) { mech.pulled = false; if (other) mech.slot = at; moveMech({ slot: at, push: 1 }, TIMES.travel * 1000); }
  else { mech.push = 1; moveMech({ slot: at }, Math.min(500, 130 + 10 * Math.abs(at - mech.slot))); }
}
// The first half of a change, in time with its sound: out, and on to the next notch if it is in this carrete.
async function pullSlide(next) {
  mech.pulled = true;
  moveMech({ push: 0 }, TIMES.out * 1000);
  await sleep(TIMES.out + .08);
  if (mech.pulled && next >= 0 && next < mech.count) moveMech({ slot: next }, 380);
}
function moveMech(to, ms) {
  const run = ++mechRun, start = performance.now(), from = { slot: mech.slot, push: mech.push };
  const tick = t => {
    if (run !== mechRun) return;
    const k = clamp((t - start) / ms), e = k * k * (3 - 2 * k);
    for (const key in to) mech[key] = from[key] + (to[key] - from[key]) * e;
    placeMech();
    if (k < 1) requestAnimationFrame(tick);
  };
  requestAnimationFrame(tick);
}
function placeMech() {
  const { slot, push, count } = mech, { pitch, arm, reach, move } = MAGAZINE;
  const shift = (el, x, y) => el?.setAttribute('transform', `translate(${move(x, y).map(n => n.toFixed(3)).join(',')})`);
  shift($('magazine'), 0, -slot * pitch);
  shift(document.querySelector('#magazine .gone .slip'), push * reach, 0);
  shift(document.querySelector('#arm .slip'), (push - 1) * reach, 0);
  // The leader lines to the slides stay on slides, wherever the carrete is; the one to the arm goes with it.
  const first = arm - slot * pitch, last = first + (count - 1) * pitch;
  aimLeader('dust', MAGAZINE.dust(clamp(6, first, last)));
  aimLeader('edges', MAGAZINE.edge(clamp(27, first, last)));
  aimLeader('scratches', MAGAZINE.knob((push - 1) * reach));
}
function aimLeader(id, [tx, ty]) {
  const g = document.querySelector(`#drawing [data-leader="${id}"]`), [line, dot] = g.children, i = SETTINGS.findIndex(s => s.id === id);
  line.setAttribute('points', leaderPath(i, tx, ty));
  dot.setAttribute('cx', tx.toFixed(2)); dot.setAttribute('cy', ty.toFixed(2));
}
