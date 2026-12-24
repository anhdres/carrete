'use strict';
/* ---------- gamepad ---------- */
// Its buttons press the keys that do the same: the cross or the left stick are the arrows, A is Enter, B is Esc,
// Start is space and the shoulder buttons are L and R. Only the right stick has a job of its own, the focus.
const PAD_KEYS = { 0: ['Enter', 'Enter'], 1: ['Escape', 'Escape'], 9: [' ', 'Space'], 4: ['l', 'KeyL'], 5: ['r', 'KeyR'] };
const PAD_ARROWS = { up: 'ArrowUp', down: 'ArrowDown', left: 'ArrowLeft', right: 'ArrowRight' };
const pads = new Map();                          // by place: what each gamepad was doing a moment ago
let padNames = null;                             // what its buttons are called, while it is the one in use

function namesOf(pad) {
  if (/054c|dualshock|dualsense|playstation|sony/i.test(pad.id)) return { act: '✕', esc: '○', lamp: 'Options', turn: 'L1 R1' };
  if (/057e|nintendo|switch|joy-con/i.test(pad.id)) return { act: 'B', esc: 'A', lamp: '+', turn: 'L R' };
  return { act: 'A', esc: 'B', lamp: 'Start', turn: 'LB RB' };
}
// Where the cross or the left stick points. A stick that is already pushed has to come well back to count as released.
function padDirection(pad, before) {
  const down = i => pad.buttons[i]?.pressed;
  if (down(12)) return 'up'; if (down(13)) return 'down'; if (down(14)) return 'left'; if (down(15)) return 'right';
  const [x = 0, y = 0] = pad.axes, far = Math.max(Math.abs(x), Math.abs(y));
  if (far < (before ? .35 : .6)) return '';
  // Halfway between two directions, the one it had wins.
  if (before && Math.abs(Math.abs(x) - Math.abs(y)) < .25) return before;
  return Math.abs(x) > Math.abs(y) ? (x < 0 ? 'left' : 'right') : (y < 0 ? 'up' : 'down');
}
function readPads(t) {
  requestAnimationFrame(readPads);
  const here = document.hasFocus() || !!casting?.screen?.document?.hasFocus();              // with another window in front, only take note
  for (const pad of navigator.getGamepads()) {
    if (!pad?.connected) continue;
    const was = pads.get(pad.index) || { buttons: [], direction: '', at: 0, next: 0 };
    pads.set(pad.index, was);
    const press = (key, code, repeat = false) => {
      if (!here) return;
      if (!padNames) { padNames = namesOf(pad); legend(); }
      (document.activeElement || document.body).dispatchEvent(new KeyboardEvent('keydown', { key, code, repeat, bubbles: true, cancelable: true }));
    };
    for (const [i, [key, code]] of Object.entries(PAD_KEYS)) {
      const down = !!pad.buttons[i]?.pressed;
      if (down && !was.buttons[i]) press(key, code);
      was.buttons[i] = down;
    }
    const direction = padDirection(pad, was.direction), key = PAD_ARROWS[direction];
    // While projecting, up and down are left to the right stick: a crooked push must not spoil the focus.
    const useful = direction && (!away() || direction === 'left' || direction === 'right' || pad.buttons[12]?.pressed || pad.buttons[13]?.pressed);
    if (direction !== was.direction) { was.next = t + 450; if (useful) press(key, key); }
    else if (useful && !away() && t > was.next) { was.next = t + 110; press(key, key, true); }      // held: only the menu runs on
    if (away()) was.next = Infinity;
    was.direction = direction;

    const y = pad.mapping === 'standard' ? pad.axes[3] || 0 : 0, push = Math.max(0, Math.abs(y) - .2) / .8;
    if (here && on && push) turnFocus(-Math.sign(y) * push * push * 14 * Math.min(.05, (t - was.at) / 1000));
    was.at = t;
  }
}
requestAnimationFrame(readPads);
for (const kind of ['keydown', 'pointerdown']) addEventListener(kind, e => { if (padNames && e.isTrusted) { padNames = null; legend(); } }, true);
