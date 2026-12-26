'use strict';
// Line drawings for the menu, in the manner of a 1970s instruction sheet. Units are centimetres,
// seen from the front and above: x runs along the lens side, y goes back, z goes up.
const INK = '#15191b', WHITE = '#fbfdfc', PAPER = '#9fd4e3', ORANGE = '#ee6a1f', IVORY = '#ece6cf';

function view(ox, oy, k) {
  const p = (x, y, z) => [ox + k * (.88 * x - .80 * y), oy + k * (-.25 * x - .335 * y - z)];
  // Shapes drawn many times side by side to give them body are black all over. In the dark they are drawn first a little
  // larger, in white, which leaves only their outline.
  const solid = s => `<g class="hull">${s}</g><g class="solid">${s}</g>`;
  const pts = a => a.map(q => p(...q).map(n => n.toFixed(2)).join(',')).join(' ');
  const poly = (a, fill = WHITE, w = .28) => `<polygon points="${pts(a)}" fill="${fill}" stroke="${INK}" stroke-width="${w}" stroke-linejoin="round"/>`;
  const line = (a, w = .2, c = INK) => `<polyline points="${pts(a)}" fill="none" stroke="${c}" stroke-width="${w}" stroke-linecap="round" stroke-linejoin="round"/>`;
  // The three faces that can be seen: front (y0), left (x0) and top (z1).
  const block = (x0, x1, y0, y1, z0, z1, front = WHITE, side = front, top = front, w) =>
    poly([[x0, y1, z0], [x0, y0, z0], [x0, y0, z1], [x0, y1, z1]], side, w) +
    poly([[x0, y0, z1], [x1, y0, z1], [x1, y1, z1], [x0, y1, z1]], top, w) +
    poly([[x0, y0, z0], [x1, y0, z0], [x1, y0, z1], [x0, y0, z1]], front, w);
  // A circle on a plane that faces the front.
  const disc = (x, y, z, r, fill, w = .2, c = INK) => {
    const [cx, cy] = p(x, y, z);
    return `<circle r="${r}" transform="matrix(${.88 * k},${-.25 * k},0,${k},${cx.toFixed(2)},${cy.toFixed(2)})" fill="${fill}" stroke="${c}" stroke-width="${w / k}"/>`;
  };
  // A level circle, and an upright post made of them, wider or narrower at the top.
  const level = (x, y, z, r, more) => { const [cx, cy] = p(x, y, z); return `<circle r="${r.toFixed(3)}" transform="matrix(${.88 * k},${-.25 * k},${-.8 * k},${-.335 * k},${cx.toFixed(2)},${cy.toFixed(2)})" ${more}/>`; };
  const post = (x, y, z0, z1, r0, r1, fill, w = .2) => {
    const steps = [...Array(61).keys()].map(i => [z0 + (z1 - z0) * i / 60, r0 + (r1 - r0) * i / 60]);
    return '<g class="edge-of">' + steps.map(([z, r]) => level(x, y, z, r, `fill="${INK}" stroke="${INK}" stroke-width="${2 * w / k}"`)).join('') + '</g>' + steps.map(([z, r]) => level(x, y, z, r, `fill="${fill}"`)).join('') +
      level(x, y, z1, r1, `fill="${fill}" stroke="${INK}" stroke-width="${w / k}"`);
  };
  // A push button standing on a level face: a short smooth cylinder. The class lets the page press it.
  const button = (x, y, z, r, h, fill, w = .2, name = '') => {
    const ring = (zz, more) => { const [cx, cy] = p(x, y, zz); return `<circle r="${r}" transform="matrix(${.88 * k},${-.25 * k},${-.8 * k},${-.335 * k},${cx.toFixed(2)},${cy.toFixed(2)})" ${more}/>`; };
    const steps = [...Array(13).keys()].map(i => z + h * i / 12);
    const s = '<g class="edge-of">' + steps.map(zz => ring(zz, `fill="${INK}" stroke="${INK}" stroke-width="${2 * w / k}"`)).join('') + '</g>' + steps.map(zz => ring(zz, `fill="${fill}"`)).join('');
    return `<g class="button" data-button="${name}">${s}${ring(z + h, `fill="${fill}" stroke="${INK}" stroke-width="${w / k}"`)}</g>`;
  };
  return { p, poly, line, block, disc, button, post, solid };
}

// The front end of a carrete, taken from a photo of a real one: the right side slopes out to a small foot, and
// below there are two openings of different width with a leg between them. In parts of its width and height.
const CARRETE = {
  front: [[0, 0], [0, .95], [.03, 1], [.76, 1], [.81, .94], [.93, .33], [1, .33], [1, 0], [.84, 0], [.77, .4], [.72, .5], [.5, .5], [.4, .39], [.4, 0], [.27, 0], [.27, .5], [.19, .5], [.09, .38], [.09, 0]],
  holes: [[[.09, 0], [.09, .38], [.19, .5], [.27, .5], [.27, 0]], [[.4, 0], [.4, .39], [.5, .5], [.72, .5], [.77, .4], [.84, 0]]],
};
function drawCarreteFront({ poly, line, solid }, x, y, z, w, h, thick, inside) {
  const at = (shape, yy) => shape.map(([a, b]) => [x + a * w, yy, z + b * h]);
  let s = '';
  for (let yy = y + thick; yy > y; yy -= .1) s += poly(at(CARRETE.front, yy), INK, .1);
  s = solid(s);
  s += CARRETE.holes.map(o => poly(at(o, y), inside, .1)).join('');
  // The ribs that hold the slides, seen through the wide opening.
  for (const a of [.69, .74]) s += line(at([[a, .5 - (a - .69)], [a + .05, .06]], y), .1);
  return s + poly(at(CARRETE.front, y), INK, .1);
}

// The carrete in the projector: the place that is at the arm, y = `arm`, holds the current slide, and place 0 is at the front.
const MAGAZINE = (() => {
  const v = view(56, 38.6, .98), [ox, oy] = v.p(0, 0, 0), arm = 11;
  return {
    v, arm, pitch: .36, reach: 7,
    move: (x, y) => { const [a, b] = v.p(x, y, 0); return [a - ox, b - oy]; },
    dust: y => v.p(-4.4, y, 8.2), edge: y => v.p(-6.8, y, 7.9), knob: x => v.p(-10 + x, arm - .6, 9.8),
  };
})();
// kinds: a letter for each place, `s` for a slide and `f` for a piece of film.
function drawMagazine(kinds) {
  const { v, arm, pitch, move } = MAGAZINE, { p, block } = v, end = arm + 49 * pitch + .7;
  const piece = (id, fill) => `<g id="${id}">${block(-6.9, -1.3, 0, .1, 3.2, 8.4, fill, fill, fill, .09)}</g>`;
  const inside = [[-9, 0, 9], [0, 0, 9], [0, 0, 2], [-9, 0, 2]].map(q => p(...q).map(n => n.toFixed(2)).join(',')).join(' ');
  let s = `<defs>${piece('mini-s', WHITE)}${piece('mini-f', '#8a5a3c')}<clipPath id="outside"><polygon points="${inside}"/></clipPath></defs>` + block(-7.2, -1, arm - .5, end, 2.4, 3.6, INK, INK, INK);
  for (let i = kinds.length - 1; i >= 0; i--) s += `<g data-slot="${i}" transform="translate(${move(0, arm + i * pitch).map(n => n.toFixed(2)).join(',')})"><g class="slip"><use href="#mini-${kinds[i]}"/></g></g>`;
  return s + drawCarreteFront(v, -7.2, arm - 1.3, 2.4, 6.2, 5.4, .8, WHITE);
}

// The open carrete, in sheet units: its slides stand one behind the other to the left, so its length runs level
// and its front, at the right, leans like the slides.
const TRAY_VIEW = { pitch: 2.8, front: 146.9, wide: 14.6, high: 13 };
function drawTrayFront() {
  const { front, wide, high } = TRAY_VIEW, at = (shape, back = 0) => shape.map(([a, b]) => `${(1 - back + a * wide * .56).toFixed(2)},${(15.2 - a * wide * .13 - b * high).toFixed(2)}`).join(' ');
  const poly = (shape, fill, back, more = '') => `<polygon points="${at(shape, back)}" fill="${fill}" stroke="${INK}" stroke-width=".14" stroke-linejoin="round"${more}/>`;
  let s = '';
  for (let back = .9; back > 0; back -= .1) s += poly(CARRETE.front, INK, back);
  s = `<g class="hull">${s}</g><g class="solid">${s}</g>`;
  s += CARRETE.holes.map(o => poly(o, DARK, 0)).join('');
  for (const a of [.61, .66, .71]) s += `<polyline points="${at([[a, .5 - Math.max(0, a - .72)], [a + .06, .03]])}" fill="none" stroke="${INK}" stroke-width=".16"/>`;
  return `<svg id="front" viewBox="0 0 10 15.4" style="left:${front - 1}rem" aria-hidden="true">${s}${poly(CARRETE.front, INK, 0)}<polyline points="${at([[.004, .02], [.004, .94], [.034, .985], [.76, .985]])}" fill="none" stroke="${DARK}" stroke-width=".14"/></svg>`;
}

// The projector. Returns the drawing and the points its leader lines go to.
function drawProjector() {
  const v = MAGAZINE.v, { p, line, block, disc, poly, button, post, solid } = v;
  let s = '';
  // Leg: a metal rod under the body, set back from its front, with a rubber foot
  s += post(12.6, 2.6, -4.9, -3.2, .72, .9, INK, .12) + post(12.6, 2.6, -3.2, .4, .36, .36, WHITE, .2);
  // Black base with the channel for the magazine
  s += block(-8.6, 16, 0, 25, 0, 2.4, INK, INK, INK);
  // Body
  s += block(0, 16, 0, 24.5, 2.4, 11.6);
  s += line([[0, 0, 3.3], [16, 0, 3.3]], .18) + line([[0, 0, 3.3], [0, 24.5, 3.3]], .18);
  const [hx, hy] = p(6, 8, 11.6);
  s += `<ellipse cx="${hx}" cy="${hy}" rx=".95" ry=".42" fill="${WHITE}" stroke="${INK}" stroke-width=".2"/><path d="M${hx - .6},${hy + .12} L${hx + .6},${hy - .12}" stroke="${INK}" stroke-width=".18"/>`;
  // Lens
  s += disc(6.2, 0, 7.4, 3.75, WHITE, .28);
  s += solid([...Array(31).keys()].map(i => disc(6.2, -.12 * i, 7.4, 3.2, INK, .1)).join(''));
  for (let a = 1.9; a < 4.9; a += .17) s += line([[6.2 + 3.2 * Math.cos(a), -.5, 7.4 + 3.2 * Math.sin(a)], [6.2 + 3.2 * Math.cos(a), -2.9, 7.4 + 3.2 * Math.sin(a)]], .1, WHITE);
  s += disc(6.2, -3.6, 7.4, 3.2, INK, .22, WHITE) + disc(6.2, -3.6, 7.4, 2.5, PAPER, .2, WHITE) + disc(6.2, -3.6, 7.4, 1.7, WHITE, .16);
  const [gx, gy] = p(6.2, -3.6, 7.4);
  s += `<path d="M${gx - .9},${gy - .2} a1,1.1 0 0 1 .8,-1" fill="none" stroke="${INK}" stroke-width=".2"/>`;
  // The carrete, which changer.js fills and moves. The slides go in through a slot in the side of the body.
  const { arm } = MAGAZINE;
  s += line([[0, arm + .05, 3.6], [0, arm + .05, 10.6]], .3) + `<g id="magazine" pointer-events="none"></g>`;
  // Outer wall of the channel, nearest to us
  s += block(-8.6, -7.8, 0, 25, 2.4, 4.6, INK, INK, INK);
  s += line([[-8.6, 0, 4.6], [-8.6, 25, 4.6]], .22, WHITE) + line([[-8.6, .2, 1], [-8.6, 24.8, 1]], .14, WHITE);
  // At the back this wall is a wider box with the two buttons: orange for the lamp, ivory to change the slide.
  s += block(-9.4, -7.6, 17, 25, 0, 5.4, INK, INK, INK) + line([[-9.4, 17, 5.4], [-7.6, 17, 5.4], [-7.6, 25, 5.4]], .14, WHITE) + line([[-9.4, 17, 5.4], [-9.4, 25, 5.4]], .14, WHITE);
  s += button(-8.5, 23.4, 5.4, .74, .9, ORANGE, .16, 'lamp') + button(-8.5, 21.2, 5.4, .74, .9, IVORY, .16, 'change');
  // Slide changer: the arm that pushes the slide across. Nothing past the side of the body can be seen.
  const seen = [[-24, arm - 1, 14], [0, arm - 1, 14], [0, arm + 1.2, 14], [0, arm + 1.2, 6], [0, arm - 1, 6], [-24, arm - 1, 6]];
  s += `<clipPath id="beside"><polygon points="${seen.map(q => p(...q).map(n => n.toFixed(2)).join(',')).join(' ')}"/></clipPath><g id="arm" pointer-events="none" clip-path="url(#beside)"><g class="slip">` +
    block(-9.6, 7.5, arm - .3, arm + .5, 9.4, 10.1, INK, INK, INK, .1) + block(-10.6, -9.4, arm - .6, arm + .8, 8.6, 10.8, WHITE, WHITE, WHITE, .2) + '</g></g>';
  return {
    svg: s + drawBeam(v),
    at: { gate: p(0, 20.2, 9.6), changer: p(-8.5, 21.2, 6), top: p(12, 19, 11.6), lens: p(6.9, -3.6, 10.2), body: p(15, 0, 10.6), base: p(15, 0, 5), arm: p(15, 0, 1.2) },
  };
}

// The light that comes out of the lens: the glass, the ends of its axis, and the four corners of the cone.
function beamShape({ p }) {
  const ring = (y, r) => { const [cx, cy] = p(6.2, y, 7.4), k = .98; return [...Array(48).keys()].map(i => { const a = i / 48 * 2 * Math.PI; return [cx + .88 * k * r * Math.cos(a), cy - .25 * k * r * Math.cos(a) - k * r * Math.sin(a)]; }); };
  const near = ring(-3.6, 2.5), far = ring(-62, 15), [ax, ay] = p(6.2, -3.6, 7.4), [bx, by] = p(6.2, -62, 7.4), long = Math.hypot(bx - ax, by - ay);
  // The outline runs along the outermost points of both circles on each side of the axis.
  const side = ([x, y]) => ((x - ax) * (by - ay) - (y - ay) * (bx - ax)) / long, most = (list, way) => list.reduce((a, b) => side(b) * way > side(a) * way ? b : a);
  return { near, axis: [[ax, ay], [bx, by]], cone: [most(near, 1), most(far, 1), most(far, -1), most(near, -1)] };
}
// The page shows and hides it with the lamp, when it projects on a television.
function drawBeam(v) {
  const { p } = v, { near, axis: [[ax, ay], [bx, by]], cone: corners } = beamShape(v);
  const cone = corners.map(q => q.map(n => n.toFixed(2)).join(',')).join(' ');
  const glass = near.map(q => q.map(n => n.toFixed(2)).join(',')).join(' ');
  const [lx, ly] = p(-8.5, 23.4, 6.3);
  return `<defs><linearGradient id="ray" gradientUnits="userSpaceOnUse" x1="${ax.toFixed(1)}" y1="${ay.toFixed(1)}" x2="${bx.toFixed(1)}" y2="${by.toFixed(1)}"><stop offset="0" stop-color="#ffe9b8" stop-opacity=".8"/><stop offset=".25" stop-color="#ffe2a6" stop-opacity=".34"/><stop offset="1" stop-color="#ffd98f" stop-opacity="0"/></linearGradient>` +
    `<radialGradient id="glow"><stop offset="0" stop-color="#ffe6ae" stop-opacity=".75"/><stop offset="1" stop-color="#ffd98f" stop-opacity="0"/></radialGradient><radialGradient id="ember"><stop offset="0" stop-color="#ff9a4a" stop-opacity=".9"/><stop offset="1" stop-color="#ff7a1f" stop-opacity="0"/></radialGradient></defs>` +
    `<g id="light" pointer-events="none"><circle cx="${lx}" cy="${ly}" r="3" fill="url(#ember)"/><g id="beam"><polygon points="${cone}" fill="url(#ray)"/><circle cx="${ax}" cy="${ay}" r="9" fill="url(#glow)"/><polygon points="${glass}" fill="#fff6dd"/></g></g>`;
}

// A length of Super 8 sound film, 7.975 mm wide with a frame every 4.234 mm. Each hole is level with
// the middle of its frame; the magnetic sound stripe runs along the other edge.
// The real frame is 4.01 mm tall; this one leaves room for the name under it.
const FILM = { mm: 34.7 / 7.975, height: 34, pitch: 4.234, frame: [1.65, 5.46, 3.62] };
function drawFilm(name, gap) {
  const { mm, height, pitch, frame } = FILM, r = n => (n * mm).toFixed(2);
  let holes = '';
  for (let k = -1; k <= 1; k++) {
    const y = height / 2 + k * pitch * mm;
    holes += `M${r(.51 + .13)},${(y - .5715 * mm).toFixed(2)} h${r(.654)} a${r(.13)},${r(.13)} 0 0 1 ${r(.13)},${r(.13)} v${r(.883)} a${r(.13)},${r(.13)} 0 0 1 -${r(.13)},${r(.13)} h-${r(.654)} a${r(.13)},${r(.13)} 0 0 1 -${r(.13)},-${r(.13)} v-${r(.883)} a${r(.13)},${r(.13)} 0 0 1 ${r(.13)},-${r(.13)} z `;
  }
  // The holes are real ones: the paper shows through.
  return `<svg viewBox="0 0 34.7 ${height}"><path fill-rule="evenodd" fill="#120f0e" d="M0,0 h34.7 v${height} h-34.7 z ${holes}"/>` +
    `<rect x="${r(7.975 - .74)}" width="${r(.69)}" height="${height}" fill="#7a5138"/><rect x="${r(.08)}" width="${r(.3)}" height="${height}" fill="#7a5138"/>${drawEdgePrint(name, (frame[0] + frame[1] / 2) * mm, height / 2 + gap, frame[1] * mm - .8)}</svg>`;
}
// The name in the maker's orange letters, on one line in the black between this frame and the next.
const ruler = new OffscreenCanvas(1, 1).getContext('2d');
function drawEdgePrint(name, x, y, width) {
  ruler.font = '700 100px Heros, Arial, sans-serif';
  const wide = t => ruler.measureText(t).width / 100, least = 1.15;      // smaller than this cannot be read
  let text = name.toUpperCase();
  while (wide(text) * least > width) text = text.replace(/.…?$/u, '…');
  const size = Math.min(1.6, width / wide(text));
  return `<text class="edge" x="${x.toFixed(2)}" y="${(y + size * .36).toFixed(2)}" text-anchor="middle" font-size="${size.toFixed(2)}">${esc(text)}</text>`;
}

// A key, a mouse or a gamepad's button for the line of help, only in outline: the page paints the one for the lamp. Whatever has no drawing is a key with its name.
function drawKey(name) {
  const svg = (w, h, inside) => `<svg viewBox="0 0 ${w} ${h}" style="width:${w / 10}rem;height:${h / 10}rem" aria-hidden="true"><g fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" stroke-linecap="round">${inside}</g></svg>`;
  const turn = { right: 0, down: 90, left: 180, up: 270 }[name];
  if (turn !== undefined) return svg(28, 28, `<rect x=".8" y=".8" width="26.4" height="26.4" rx="4"/><path transform="rotate(${turn} 14 14)" d="M7.5 14H20.5M15.8 9.3L20.5 14L15.8 18.7"/>`);
  if (name === 'enter') return svg(28, 28, `<path d="M4 .8H24Q27.2 .8 27.2 4V24Q27.2 27.2 24 27.2H10.5Q7.3 27.2 7.3 24V14.4H4Q.8 14.4 .8 11.2V4Q.8 .8 4 .8Z"/><path d="M21.6 7.5V17.5H13M16.4 14.1L13 17.5L16.4 20.9"/>`);
  if (name.startsWith('mouse')) {
    const pressed = { 'mouse-left': 'M10 .8V11.5H.8V10A9.2 9.2 0 0 1 10 .8Z', 'mouse-right': 'M10 .8V11.5H19.2V10A9.2 9.2 0 0 0 10 .8Z' }[name];
    return svg(20, 28, `<rect x=".8" y=".8" width="18.4" height="26.4" rx="9.2"/>` + (pressed ? `<path d="M.8 11.5H19.2M10 .8V11.5"/><path fill="currentColor" d="${pressed}"/>`
      : `<rect fill="currentColor" x="8.4" y="9.5" width="3.2" height="9" rx="1.6"/><path d="M7.4 6.6L10 4.2L12.6 6.6M7.4 21.4L10 23.8L12.6 21.4"/>`));
  }
  if (padNames) return drawPadButton(name, svg);
  return `<kbd>${name}</kbd>`;
}
// The same for a gamepad: `stick-L-left-right`, `cross-up`, `shoulder-L-LB`, or the name of a button. Black shows where to push.
function drawPadButton(name, svg) {
  const [kind, side, ...rest] = name.split('-'), turns = { right: 0, down: 90, left: 180, up: 270 };
  const letters = (text, x, y, size) => `<text x="${x}" y="${y}" fill="currentColor" stroke="none" font-weight="700" font-size="${size}" text-anchor="middle">${text}</text>`;
  const each = (ways, d) => ways.map(way => `<path fill="currentColor" transform="rotate(${turns[way]} 16 16)" d="${d}"/>`).join('');
  if (kind === 'stick') return svg(32, 32, `<circle cx="16" cy="16" r="9.2"/>${letters(side, 16, 20.2, 12)}${each(rest, 'M28 13.4L30.8 16L28 18.6Z')}`);
  if (kind === 'cross') return svg(32, 32, `<path d="M13 3H19Q20.5 3 20.5 4.5V11.5H27.5Q29 11.5 29 13V19Q29 20.5 27.5 20.5H20.5V27.5Q20.5 29 19 29H13Q11.5 29 11.5 27.5V20.5H4.5Q3 20.5 3 19V13Q3 11.5 4.5 11.5H11.5V4.5Q11.5 3 13 3Z"/>` +
    each([side, ...rest], 'M20.5 11.5H27.5Q29 11.5 29 13V19Q29 20.5 27.5 20.5H20.5Z'));
  if (kind === 'shoulder') return svg(36, 28, `<path${side === 'R' ? ' transform="matrix(-1 0 0 1 36 0)"' : ''} d="M.8 21V17Q.8 4.8 14 4.8H32Q35.2 4.8 35.2 8V21Q35.2 24.2 32 24.2H4Q.8 24.2 .8 21Z"/>${letters(rest[0], 18.5, 19.4, 12.5)}`);
  if (name === '✕') return svg(28, 28, '<circle cx="14" cy="14" r="13.2"/><path d="M9.5 9.5L18.5 18.5M18.5 9.5L9.5 18.5"/>');
  if (name === '○') return svg(28, 28, '<circle cx="14" cy="14" r="13.2"/><circle cx="14" cy="14" r="5.4"/>');
  if (name.length === 1) return svg(28, 28, `<circle cx="14" cy="14" r="13.2"/>${letters(name, 14, 19, 14)}`);
  return `<kbd class="pill">${name}</kbd>`;
}

// The buttons at the top: Material Symbols, by Google.
const ICONS = {
  cast: 'M481-480Zm400-260v520q0 24.75-17.62 42.37Q845.75-160 821-160H630q-12.75 0-21.37-8.68-8.63-8.67-8.63-21.5 0-12.82 8.63-21.32 8.62-8.5 21.37-8.5h191v-520H141v30q0 12.75-8.68 21.37-8.67 8.63-21.5 8.63-12.82 0-21.32-8.63Q81-697.25 81-710v-30q0-24.75 17.63-42.38Q116.25-800 141-800h680q24.75 0 42.38 17.62Q881-764.75 881-740ZM310.53-160q-11.73 0-20.53-7.33T279-187q-9-69-56.5-117.5T107-362q-11-2-18.5-11.05T81-393.69Q81-406 88.5-415q7.5-9 18.5-8 93 9 158 75.5T340-188q2 11.79-7.5 19.89Q323-160 310.53-160ZM471-160q-12 0-21-8t-10-20q-11-134-103.5-229T111-523q-13-1-21.5-10.05-8.5-9.06-8.5-21.13Q81-567 91.5-575.5T116-583q154.76 12.84 263.38 123.42T500-193q1 14-7.62 23.5-8.63 9.5-21.38 9.5Zm-352.14 0Q102-160 90.5-171.64T79-200.14Q79-217 90.64-228.5t28.5-11.5q16.86 0 28.36 11.64t11.5 28.5q0 16.86-11.64 28.36t-28.5 11.5Z',
  cast_connected: 'M741-630v300q0 12.75-8.62 21.37Q723.75-300 711-300h-99q-12.75 0-21.37-8.68-8.63-8.67-8.63-21.5 0-12.82 8.63-21.32 8.62-8.5 21.37-8.5h69v-240H394q-12.75 0-21.37-8.68-8.63-8.67-8.63-21.5 0-12.82 8.63-21.32 8.62-8.5 21.37-8.5h317q12.75 0 21.38 8.62Q741-642.75 741-630ZM480-480Zm401-260v520q0 24.75-17.62 42.37Q845.75-160 821-160H630q-12.75 0-21.37-8.68-8.63-8.67-8.63-21.5 0-12.82 8.63-21.32 8.62-8.5 21.37-8.5h191v-520H141v30q0 12.75-8.68 21.37-8.67 8.63-21.5 8.63-12.82 0-21.32-8.63Q81-697.25 81-710v-30q0-24.75 17.63-42.38Q116.25-800 141-800h680q24.75 0 42.38 17.62Q881-764.75 881-740ZM310.53-160q-11.73 0-20.53-7.33T279-187q-9-69-56.5-117.5T107-362q-11-2-18.5-11.05T81-393.69Q81-406 88.5-415q7.5-9 18.5-8 93 9 158 75.5T340-188q2 11.79-7.5 19.89Q323-160 310.53-160ZM471-160q-12 0-21-8t-10-20q-11-134-103.5-229T111-523q-13-1-21.5-10.05-8.5-9.06-8.5-21.13Q81-567 91.5-575.5T116-583q154.76 12.84 263.38 123.42T500-193q1 14-7.62 23.5-8.63 9.5-21.38 9.5Zm-352.14 0Q102-160 90.5-171.64T79-200.14Q79-217 90.64-228.5t28.5-11.5q16.86 0 28.36 11.64t11.5 28.5q0 16.86-11.64 28.36t-28.5 11.5Z',
  display_add: 'M140-780v19-19 520-520Zm190 580H140q-24 0-42-18t-18-42v-520q0-24 18-42t42-18h353q12.75 0 21.38 8.68 8.62 8.67 8.62 21.5 0 12.82-8.62 21.32-8.63 8.5-21.38 8.5H140v520h680v-244q0-13 8.68-21 8.67-8 21.5-8 12.82 0 21.32 8.62 8.5 8.63 8.5 21.38v243q0 24-18 42t-42 18H630v50q0 12.75-8.62 21.37Q612.75-120 600-120H360q-12.75 0-21.37-8.63Q330-137.25 330-150v-50Zm402-532h-98q-12.75 0-21.37-8.68-8.63-8.67-8.63-21.5 0-12.82 8.63-21.32 8.62-8.5 21.37-8.5h98v-98q0-12.75 8.68-21.38 8.67-8.62 21.5-8.62 12.82 0 21.32 8.62 8.5 8.63 8.5 21.38v98h98q12.75 0 21.38 8.68 8.62 8.67 8.62 21.5 0 12.82-8.62 21.32-8.63 8.5-21.38 8.5h-98v98q0 12.75-8.68 21.37-8.67 8.63-21.5 8.63-12.82 0-21.32-8.63-8.5-8.62-8.5-21.37v-98Z',
  tv_displays: 'M109.82-327Q97-327 88.5-335.63 80-344.25 80-357v-463q0-24.75 17.63-42.38Q115.25-880 140-880h544q12.75 0 21.38 8.68 8.62 8.67 8.62 21.5 0 12.82-8.62 21.32-8.63 8.5-21.38 8.5H140v463q0 12.75-8.68 21.37-8.67 8.63-21.5 8.63ZM478-80q-12.75 0-21.37-8.63Q448-97.25 448-110v-50H300q-24 0-42-18t-18-42v-440q0-24 18-42t42-18h560q24 0 42 18t18 42v440q0 24-18 42t-42 18H712v50q0 12.75-8.62 21.37Q694.75-80 682-80H478ZM300-220h560v-440H300v440Zm280-220Z',
  fullscreen: 'M180-180h103q12.75 0 21.38 8.68 8.62 8.67 8.62 21.5 0 12.82-8.62 21.32-8.63 8.5-21.38 8.5H150q-12.75 0-21.37-8.63Q120-137.25 120-150v-133q0-12.75 8.68-21.38 8.67-8.62 21.5-8.62 12.82 0 21.32 8.62 8.5 8.63 8.5 21.38v103Zm600 0v-103q0-12.75 8.68-21.38 8.67-8.62 21.5-8.62 12.82 0 21.32 8.62 8.5 8.63 8.5 21.38v133q0 12.75-8.62 21.37Q822.75-120 810-120H677q-12.75 0-21.37-8.68-8.63-8.67-8.63-21.5 0-12.82 8.63-21.32 8.62-8.5 21.37-8.5h103ZM180-780v103q0 12.75-8.68 21.37-8.67 8.63-21.5 8.63-12.82 0-21.32-8.63-8.5-8.62-8.5-21.37v-133q0-12.75 8.63-21.38Q137.25-840 150-840h133q12.75 0 21.38 8.68 8.62 8.67 8.62 21.5 0 12.82-8.62 21.32-8.63 8.5-21.38 8.5H180Zm600 0H677q-12.75 0-21.37-8.68-8.63-8.67-8.63-21.5 0-12.82 8.63-21.32 8.62-8.5 21.37-8.5h133q12.75 0 21.38 8.62Q840-822.75 840-810v133q0 12.75-8.68 21.37-8.67 8.63-21.5 8.63-12.82 0-21.32-8.63-8.5-8.62-8.5-21.37v-103Z',
  fullscreen_exit: 'M253-253H150q-12.75 0-21.37-8.68-8.63-8.67-8.63-21.5 0-12.82 8.63-21.32 8.62-8.5 21.37-8.5h133q12.75 0 21.38 8.62Q313-295.75 313-283v133q0 12.75-8.68 21.37-8.67 8.63-21.5 8.63-12.82 0-21.32-8.63-8.5-8.62-8.5-21.37v-103Zm454 0v103q0 12.75-8.68 21.37-8.67 8.63-21.5 8.63-12.82 0-21.32-8.63-8.5-8.62-8.5-21.37v-133q0-12.75 8.63-21.38Q664.25-313 677-313h133q12.75 0 21.38 8.68 8.62 8.67 8.62 21.5 0 12.82-8.62 21.32-8.63 8.5-21.38 8.5H707ZM253-707v-103q0-12.75 8.68-21.38 8.67-8.62 21.5-8.62 12.82 0 21.32 8.62 8.5 8.63 8.5 21.38v133q0 12.75-8.62 21.37Q295.75-647 283-647H150q-12.75 0-21.37-8.68-8.63-8.67-8.63-21.5 0-12.82 8.63-21.32 8.62-8.5 21.37-8.5h103Zm454 0h103q12.75 0 21.38 8.68 8.62 8.67 8.62 21.5 0 12.82-8.62 21.32-8.63 8.5-21.38 8.5H677q-12.75 0-21.37-8.63Q647-664.25 647-677v-133q0-12.75 8.68-21.38 8.67-8.62 21.5-8.62 12.82 0 21.32 8.62 8.5 8.63 8.5 21.38v103Z',
  power_off: 'M412-120q-12.75 0-21.37-8.63Q382-137.25 382-150v-88L256-377q-7.65-7.86-11.83-18.21Q240-405.57 240-417v-192.32q0-24.68 17-42.18t41-17.5l60 60h-58v191l142 155.7v82.3h76v-82l49-54L88-795q-9-9-9-21t9-21q9-9 21-9t21 9l708 708q9 9 9 21t-9 21q-9 9-21 9t-21-9L610-273l-32 35v88q0 12.75-8.62 21.37Q560.75-120 548-120H412Zm280-240-32-32v-217H443L342-710v-100q0-12.75 8.68-21.38 8.67-8.62 21.5-8.62 12.82 0 21.32 8.62 8.5 8.63 8.5 21.38v141h156v-141q0-12.75 8.68-21.38 8.67-8.62 21.5-8.62 12.82 0 21.32 8.62 8.5 8.63 8.5 21.38v171l-30-30h72q24.75 0 42.38 17.62Q720-633.75 720-609v194q0 11.38-3.5 21.69T705-375l-13 15ZM553-499Zm-114 55Z',
};
const drawIcon = name => `<svg viewBox="0 -960 960 960" fill="currentColor" aria-hidden="true"><path d="${ICONS[name]}"/></svg>`;
// The folder beside its name.
function drawFolder() {
  return `<svg viewBox="0 0 30 25" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round" aria-hidden="true"><path d="M1.5 4.5Q1.5 2.5 3.5 2.5H10L12.8 5.8H26.5Q28.5 5.8 28.5 7.8V20.5Q28.5 22.5 26.5 22.5H3.5Q1.5 22.5 1.5 20.5ZM1.5 9.7H28.5"/></svg>`;
}
// The triangle that goes with a notice.
function drawNotice() {
  return `<svg viewBox="0 0 7 6.3" aria-hidden="true"><path d="M3.5 .5L6.6 5.8H.4Z" fill="${WHITE}" stroke="${INK}" stroke-width=".36" stroke-linejoin="round"/>` +
    `<path d="M3.5 2.3V3.9" stroke="${INK}" stroke-width=".56" stroke-linecap="round"/><circle class="tip" cx="3.5" cy="4.9" r=".34" fill="${INK}"/></svg>`;
}

// The name of the program, in heavy round letters that nearly close, as on the projectors of the time.
function drawTitle() {
  const n = v => +v.toFixed(1), top = 97, base = 243, stem = 49;      // of the small letters
  // Where an oval crosses a height, on its right (1) or left (-1) side.
  const at = ([cx, cy, rx, ry], y, side) => n(cx + side * rx * Math.sqrt(1 - ((y - cy) / ry) ** 2));
  const oval = ([cx, cy, rx, ry], turn) => `M${cx - rx} ${cy}a${rx} ${ry} 0 1 ${turn} ${2 * rx} 0a${rx} ${ry} 0 1 ${turn} ${-2 * rx} 0z`;
  const letters = {
    C(x) {
      const out = [x + 116, 143.5, 116, 103.5], hole = [x + 116, 143.5, 58, 59.5], a = 136.5, b = 150.5;
      return [232, `M${at(out, a, 1)} ${a}A116 103.5 0 1 0 ${at(out, b, 1)} ${b}H${at(hole, b, 1)}A58 59.5 0 1 1 ${at(hole, a, 1)} ${a}Z`];
    },
    a: x => [188, oval([x + 94, 170, 94, 80.5], 1) + oval([x + 94, 170, 40, 42], 0) + `M${x + 134} ${top}H${x + 188}V${base}H${x + 134}Z`],
    r: x => [108, `M${x} ${base}V${top}H${x + stem}V125C${x + 59} 103 ${x + 80} 92 ${x + 108} 92V140C${x + 72} 140 ${x + stem} 152 ${x + stem} 190V${base}Z`],
    e(x) {
      const out = [x + 92, 170, 92, 80.5], hole = [x + 92, 170, 40, 42], a = 151, b = 184, c = 194;
      return [184, `M${at(out, b, 1)} ${b}A92 80.5 0 1 0 ${at(out, c, 1)} ${c}H${at(hole, c, 1)}A40 42 0 0 1 ${at(hole, b, -1)} ${b}Z` +
        `M${at(hole, a, -1)} ${a}A40 42 0 0 1 ${at(hole, a, 1)} ${a}Z`];
    },
    t: x => [108, `M${x + 29} 53H${x + 29 + stem}V${top}H${x + 108}V131H${x + 29 + stem}V${base}H${x + 29}V131H${x}V${top}H${x + 29}Z`],
  };
  let x = 0, d = '';
  [...'Carrete'].forEach((l, i) => { const [wide, path] = letters[l](x); d += path; x += wide + [8, 14, 10, 4, 6, 6, 0][i]; });
  return `<svg viewBox="0 36 ${x} 215" aria-hidden="true"><path fill="currentColor" d="${d}"/></svg>`;
}

// The case for two carretes, after a photo of a real one: a deep gray box with a wider frame around its front, a notch
// to open it by, and a cream lid with a yellowed label. The lid is hinged along its lower edge. The carretes are as long
// as the case; one only moves forward, and what is still inside is cut off by the edges of the opening.
const GRAY = '#d5dcde', DARK = '#4f717c', LABEL = '#ead29f';
const CASE = { v: view(17.72, 19.7, 1), deep: 21, left: -.5, right: 13.4, low: .35, high: 7.3, places: [0, 6.9], out: 8 };
// What all the cases share: the case itself, a carrete, and what can be seen of each of the two.
function drawCaseParts() {
  const { v, deep, left: l, right: r, low, high, out, places } = CASE, { p, poly, line, block } = v, top = 7.9;
  let s = block(0, 6, .7, deep - .5, .4, 1.7, INK, INK, INK, .1);
  for (let y = deep - .9; y > 1; y -= .72) s += block(.25, 5.75, y, y + .12, 1.5, 6.7, WHITE, WHITE, WHITE, .14);
  s += drawCarreteFront(v, 0, 0, .4, 6, 5.8, .7, DARK);
  // Body, with a runner along the foot and a rim on top; then the frame, its notch and the opening.
  const [a, b] = [l - .3, r + .3], [fl, fr] = [l - .6, r + .6], notch = [4.9, 8];
  const shell = block(a, b, 1.4, deep, 0, high + .2, GRAY) + line([[a, deep, .7], [a, 1.4, .7]], .14) + line([[a + .6, deep - .5, high + .2], [b - .5, deep - .5, high + .2], [b - .5, 1.4, high + .2]], .14) +
    block(fl, fr, 0, 1.4, 0, top, GRAY) + poly([[l, 0, low], [r, 0, low], [r, 0, high], [l, 0, high]], DARK, .2) +
    poly([[notch[0], 0, high], [notch[0], 0, top], [notch[0], .6, top], [notch[1], .6, top], [notch[1], 0, top], [notch[1], 0, high]], DARK, .2) +
    line([[6.45, 0, low], [6.45, 0, high]], .3);
  const seen = places.map((x, i) => {
    const from = i ? 6.6 : l, to = i ? r : 6.35;
    const edge = [[from, 0, high], [to, 0, high], [to, -out - 1, high], [to, -out - 1, low], [from, -out - 1, low], [from, 0, low]];
    return `<clipPath id="place${i}"><polygon points="${edge.map(q => p(...q).map(n => n.toFixed(2)).join(',')).join(' ')}"/></clipPath>`;
  }).join('');
  return `<svg id="parts" aria-hidden="true"><defs>${seen}<g id="carrete">${s}</g><g id="case">${shell}</g></defs></svg>`;
}
// cars: [{id, aria}], one or two. first and last: the numbers on the lid. The front of the chosen carrete turns orange.
function drawBox(cars, first, last, seed) {
  const { v: { p }, left: l, right, low, high, places } = CASE, w = right - l, h = high - low, r = rngFrom(seed);
  const carrete = (c, i) => {
    const [ox, oy] = p(0, 0, 0), [x, y] = p(places[i], 0, 0);
    const face = CARRETE.front.map(([a, b]) => p(places[i] + a * 6, 0, .4 + b * 5.8).map(n => n.toFixed(2)).join(',')).join(' ');
    return `<g class="car" data-car="${c.id}" role="option" aria-label="${c.aria}" clip-path="url(#place${i})"><g class="pull"><use href="#carrete" x="${(x - ox).toFixed(2)}" y="${(y - oy).toFixed(2)}"/>` +
      `<polygon class="face" points="${face}" stroke="${INK}" stroke-width=".22" stroke-linejoin="round"/></g></g>`;
  };
  // The lid is drawn on its own plane, from its middle; the page turns it: first one sees the outside, then the inside.
  const tongue = [4.9 - l - w / 2, 8 - l - w / 2];
  const panel = `<path fill="${IVORY}" stroke="${INK}" stroke-width=".24" stroke-linejoin="round" d="M${-w / 2} ${h / 2}V${-h / 2}H${tongue[0]}v-.5H${tongue[1]}v.5H${w / 2}V${h / 2}Z"/>`;
  // Worn places and specks on the label, never the same ones.
  let wear = '';
  for (const side of [-1, 1]) {
    const x = side * (2 + r() * 2.4), y = -1.2 + r() * 2, edge = [...Array(9).keys()].map(i => { const a = i / 9 * 6.283, d = .55 + r() * .75; return `${(x + 1.3 * d * Math.cos(a)).toFixed(2)},${(y + d * Math.sin(a)).toFixed(2)}`; });
    wear += `<polygon class="wear" points="${edge.join(' ')}" fill="#f4e6c4"/>`;
  }
  for (let i = 0; i < 7; i++) wear += `<circle class="wear" cx="${((r() - .5) * 11.6).toFixed(2)}" cy="${((r() - .5) * 4.6).toFixed(2)}" r="${(.05 + r() * .07).toFixed(2)}" fill="#c08a3e"/>`;
  // The numbers in ballpoint, one on each side of the printed line, the dash next to the first: across the line it would read as a plus.
  const single = first === last, digits = String(last).length, tall = Math.min(2.8, 4.4 / (.63 * digits));
  const number = (n, x) => {
    const { strokes, wide } = writeByHand(n, r), k = tall / 19;
    x = Math.max(x, -5.75 + wide * k / 2);
    return `<g transform="translate(${x.toFixed(2)},${(.1 + (r() - .5) * .3).toFixed(2)}) rotate(${((r() - .5) * 5).toFixed(1)}) scale(${k.toFixed(3)}) translate(${(-wide / 2).toFixed(1)},-9.5)">${strokes.map(q => penLine(q)).join('')}</g>`;
  };
  const dash = `<path d="M-1.05 ${(.15 + r() * .2).toFixed(2)}Q-.75 ${(-.05 + r() * .2).toFixed(2)} -.4 ${(r() * .2).toFixed(2)}" stroke="${PEN}" stroke-width="${(tall / 19 * 1.35).toFixed(2)}"/>`;
  const label = `<rect x="${.5 - w / 2}" y="${.5 - h / 2}" width="${w - 1}" height="${h - 1}" rx=".25" fill="${LABEL}" stroke="${INK}" stroke-width=".1"/>${wear}<path d="M0 ${.7 - h / 2}V${h / 2 - 1.1}" stroke="${INK}" stroke-width=".2"/>` +
    `<g fill="none" stroke-linecap="round" stroke-linejoin="round">${number(first, single ? -3.1 : -1.4 - tall * .33 * String(first).length)}${single ? '' : dash + number(last, 3.05)}</g>`;
  const lid = (kind, inside) => `<g class="lid ${kind}"><g transform="matrix(1,0,0,-1,${l + w / 2},${h / 2})">${inside}</g></g>`;
  return `<svg viewBox="0 0 30.85 22.87"><use href="#case"/>${lid('inside', panel)}${cars.map(carrete).reverse().join('')}${lid('outside', panel + label)}</svg>`;
}

// Text as the lab's dot matrix printer left it on a mount: 5 by 7 pins, capitals only. Each glyph is
// five columns, top pin in the lowest bit, from the space up to the underscore.
const PINS = ('0000000000 00005f0000 0007000700 147f147f14 242a7f2a12 2313086462 3649552250 0005030000 001c224100 0041221c00 14083e0814 08083e0808 0050300000 0808080808 0060600000 2010080402 ' +
  '3e5149453e 00427f4000 4261514946 2141454b31 1814127f10 2745454539 3c4a494930 0171090503 3649494936 064949291e 0036360000 0056360000 0814224100 1414141414 0041221408 0201510906 ' +
  '324979413e 7e1111117e 7f49494936 3e41414122 7f4141221c 7f49494941 7f09090901 3e4149497a 7f0808087f 00417f4100 2040413f01 7f08142241 7f40404040 7f020c027f 7f0408107f 3e4141413e ' +
  '7f09090906 3e4151215e 7f09192946 4649494931 01017f0101 3f4040403f 1f2040201f 3f4038403f 6314081463 0708700807 6151494543 007f414100 0204081020 0041417f00 0402010204 4040404040').split(' ')
  .map(h => h.match(/../g).map(n => parseInt(n, 16)));
const MORE_PINS = { '`': [0, 1, 2, 4, 0], '{': [0, 8, 54, 65, 0], '|': [0, 0, 127, 0, 0], '}': [0, 65, 54, 8, 0], '~': [8, 4, 8, 16, 8] };
const ACCENTS = {                                // [column, row] over or under the letter
  '\u0301': [[2, -2], [3, -3]], '\u0300': [[2, -2], [1, -3]], '\u0302': [[1, -2], [2, -3], [3, -2]], '\u0303': [[0, -2], [1, -3], [2, -2], [3, -3]],
  '\u0308': [[1, -2], [3, -2]], '\u030a': [[2, -2], [2, -3]], '\u0327': [[2, 7], [1, 8]],
};
// Fits the text in `width` rem, smaller first and then cut short. Null if there is a letter the printer lacks.
function drawDotMatrix(text, width) {
  const cells = [];
  for (const ch of text.toUpperCase().normalize('NFD')) {
    if (ACCENTS[ch]) { cells.at(-1)?.push(...ACCENTS[ch]); continue; }
    const pins = PINS[ch.charCodeAt(0) - 32] || MORE_PINS[ch];
    if (!pins) return null;
    cells.push(pins.flatMap((bits, x) => [0, 1, 2, 3, 4, 5, 6].filter(y => bits >> y & 1).map(y => [x, y])));
  }
  const pitch = clamp(width / (cells.length * 6), .155, .21), fit = Math.floor(width / pitch / 6);
  if (cells.length > fit) cells.splice(fit - 3, Infinity, ...Array(3).fill([[1, 6], [2, 6], [1, 5], [2, 5]]));
  const r = rngFrom(text), lean = [0, 1, 2, 3, 4, 5, 6].map(y => (6 - y) * .07 + (r() - .5) * .16);   // the head never came back to quite the same place
  let dots = '';
  cells.forEach((cell, i) => {
    const dy = (r() - .5) * .3, ink = .72 + r() * .28;
    for (const [x, y] of cell) {
      const a = ink * (r() < .06 ? .45 : .8 + r() * .2);
      dots += `<circle cx="${(i * 6 + x + .8 + (lean[y] ?? .5) + (r() - .5) * .14).toFixed(2)}" cy="${(y + 3.7 + dy + (r() - .5) * .14).toFixed(2)}" r="${(.5 + r() * .12).toFixed(2)}" opacity="${a.toFixed(2)}"/>`;
    }
  });
  const w = cells.length * 6 + 1, h = 13;
  return `<svg class="pins" viewBox="0 0 ${w} ${h}" style="width:${(w * pitch).toFixed(2)}rem;height:${(h * pitch).toFixed(2)}rem" fill="#4d3530" aria-hidden="true">${dots}</svg>`;
}

// The number as somebody wrote it by hand: green ballpoint on a mount, scratched with a point on film. Each digit is a few strokes in a
// box of 10 by 16; a stroke is a list of runs, and the pen turns sharply from one run to the next.
const DIGITS = [
  [[[6.2, 1], [2.4, 2.8], [.8, 9], [3, 15], [7, 14.4], [9.2, 8], [7.4, 2], [4.6, .9]]],
  [[[1.8, 5], [3.8, 3], [5.6, .6]], [[4.9, 8], [4.3, 15.6]]],
  [[[1, 4.2], [3, 1], [7, 1], [8, 4.6], [5.4, 9.4], [1, 14.8]], [[4, 13.9], [9.6, 14.7]]],
  [[[1.2, 2.5], [5, .6], [8, 3.2], [6.5, 6.4], [3.8, 7.3]], [[8, 8.6], [8.6, 12.4], [5, 15.6], [.8, 13.8]]],
  [[[3.6, .9], [2.6, 5], [.9, 9.9]], [[5, 9.7], [9.7, 9.1]]],
  [[[2.7, 1.5], [2.2, 4], [1.8, 7]], [[5, 5.9], [8.6, 8.6], [8, 13.2], [4.4, 15.5], [.8, 14]]],
  [[[7, .8], [3.4, 4.5], [1.2, 10], [2.6, 14.9], [6.4, 14.8], [8.2, 11.4], [6, 8.6], [3, 9.6], [1.5, 12]]],
  [[[1, 1.9], [5, 1.7], [9, 1.2]], [[6.4, 7], [4, 15.6]]],
  [[[7.8, 2.6], [4.6, .8], [2, 3.4], [4.6, 7.2], [8, 11], [5.2, 15.4], [1.6, 12.6], [4, 8.2], [7.4, 5.2], [7.7, 2.2]]],
  [[[8, 3.4], [5, .8], [1.6, 3.8], [3.2, 8], [7, 6.6], [8.2, 3]], [[7.7, 9], [6.4, 15.6]]],
];
const SECOND_STROKES = { 4: [[[6.9, 4.4], [6.4, 10], [5.8, 16]]], 5: [[[2.6, 1.6], [5.6, 1.5], [9.2, .9]]], 7: [[[2.9, 8.5], [5.6, 8.2], [8.7, 7.7]]] };
function writeByHand(number, r) {
  const off = n => (r() - .5) * n, text = String(number), strokes = [];
  let x = 0;
  for (const ch of text) {
    const size = 1 + off(.14), dy = off(1.6), wide = 1 + off(.2);
    for (const stroke of [DIGITS[ch], SECOND_STROKES[ch]]) {
      if (!stroke) continue;
      const line = [];                           // the stroke as points a short step apart
      let last = null;
      for (const run of stroke) {
        const pts = run.map(([a, b]) => [x + (a + off(.9)) * wide * size, 1.5 + dy + (b + off(.9)) * size]);
        if (last) pts.unshift(last);
        for (let i = 0; i < pts.length - 1; i++) {      // a smooth curve through the points
          const a = pts[i - 1] || pts[i], b = pts[i], c = pts[i + 1], e = pts[i + 2] || c, n = Math.ceil(Math.hypot(c[0] - b[0], c[1] - b[1]) / .8);
          for (let k = 0; k < n; k++) {
            const t = k / n, at = j => .5 * (2 * b[j] + (c[j] - a[j]) * t + (2 * a[j] - 5 * b[j] + 4 * c[j] - e[j]) * t * t + (3 * b[j] - a[j] - 3 * c[j] + e[j]) * t ** 3);
            line.push([at(0), at(1)]);
          }
        }
        last = pts.at(-1);
      }
      strokes.push([...line, last]);
    }
    x += (ch === '1' ? 8.6 : 12) + off(1.2);
  }
  return { strokes, wide: x };
}
function drawHandwritten(number, seed, tool, place = '') {
  const r = rngFrom(seed), { strokes, wide: x } = writeByHand(number, r), text = String(number);
  const height = 1.85, k = height / 19, turn = ((r() - .5) * 9 - 2).toFixed(1);
  return `<svg class="${tool === ballpoint ? 'pen' : 'scratch'}" viewBox="0 0 ${x.toFixed(1)} 19" style="${place}width:${(x * k).toFixed(2)}rem;height:${height}rem;transform:rotate(${turn}deg)" role="img" aria-label="${text}">` +
    `<g fill="none" stroke-linecap="round" stroke-linejoin="round">${strokes.map(p => tool(p, r)).join('')}</g></svg>`;
}
const segment = (a, b, color, width, alpha) => `<path d="M${a.map(n => n.toFixed(2))}L${b.map(n => n.toFixed(2))}" stroke="${color}" stroke-width="${width.toFixed(2)}" opacity="${alpha.toFixed(2)}"/>`;
// For the lids, which can be many: the same pen in one line.
const PEN = '#157347';
const penLine = p => `<path d="M${p.map(q => q.map(n => n.toFixed(1))).join('L')}" stroke="${PEN}" stroke-width="1.4"/>`;
// A thin line that the ball inks unevenly: lighter where the hand runs, with a drop where it stops.
function ballpoint(p, r) {
  let ink = .85, s = '';
  for (let i = 1; i < p.length; i++) {
    ink = clamp(ink + (r() - .5) * .3, .5, 1);
    s += segment(p[i - 1], p[i], PEN, 1.05 + ink * .35, r() < .04 ? .3 : ink);
  }
  const end = p.at(-1);
  return s + segment(end, end, '#0f5c38', 1.75, .85);
}
// Scraped into the emulsion with a point: it cuts in short straight pulls, skips, runs a little too far
// and goes over the line again without quite following it. The amber lower layer shows along the cut.
function scratch(p, r) {
  const off = n => (r() - .5) * n;
  let under = '', over = '';
  for (const again of [0, 1]) {
    const dx = again * off(1.5), dy = again * off(1), q = [];
    for (let i = 0; i < p.length - 2; i += 3) q.push(p[i]);
    q.push(p.at(-1));
    const [a, b] = q.slice(-2), far = .15 + r() * .3;
    q[q.length - 1] = [b[0] + (b[0] - a[0]) * far, b[1] + (b[1] - a[1]) * far];
    const cut = q.map(([x, y]) => [x + dx + off(.45), y + dy + off(.45)]), n = cut.length - 1;
    for (let i = again && Math.floor(r() * n / 2); i < n; i++) {
      if (again && r() < .3) continue;
      const deep = (again ? .35 : .75) + r() * .45 - .3 * i / n, skip = !again && r() < .16;
      const end = skip ? [(cut[i][0] * 2 + cut[i + 1][0]) / 3, (cut[i][1] * 2 + cut[i + 1][1]) / 3] : cut[i + 1];
      under += segment(cut[i], end, '#b8692a', deep + .55, .6);
      over += segment(cut[i], end, '#fff4dc', deep, .75 + r() * .25);
    }
  }
  for (const [x, y] of p) if (r() < .07) { const c = [x + off(4), y + off(4)]; over += segment(c, [c[0] + off(.6), c[1] + off(.6)], '#d9a566', .3, .7); }
  return under + over;
}
