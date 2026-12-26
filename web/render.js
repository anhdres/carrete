'use strict';
// Draws what the projector throws on the wall: one slide in the gate, lit by a warm lamp.

const FRAG = `#version 300 es
precision highp float;
precision highp int;
uniform vec2 res;        // canvas, px
uniform vec2 halfSize;   // half of the slide window, px
uniform vec2 gateHalf;   // half of the projector gate, px
uniform vec2 offset;     // slide position relative to the gate, px
uniform vec2 jolt;       // whole-projector shake, px
// open: how much of the gate the slide lets light through while it moves
uniform float tilt, blur, open, lamp, warm, dirt, scratches, edges, seed, hasSlide;
uniform float veil, leak;        // light that got into the reel, 0..1, and where it came in
uniform float film, frameSeed;   // film: 8mm clip instead of a slide; the seed changes every film frame
uniform float grit;              // how much grain the film has
uniform vec2 weave;              // film frame wandering in the gate, px
uniform vec3 lines;              // running scratches, 0..1 across the frame (negative: none)
uniform sampler2D photo, slideDirt, gateDirt;
out vec4 color;

float hash(vec2 p){ p = fract(p*vec2(123.34, 456.21)); p += dot(p, p+45.32); return fract(p.x*p.y); }
float noise(vec2 p){ vec2 i=floor(p), f=fract(p); f=f*f*(3.-2.*f);
  return mix(mix(hash(i),hash(i+vec2(1,0)),f.x), mix(hash(i+vec2(0,1)),hash(i+vec2(1,1)),f.x), f.y); }
// Film grain: k gives every frame a pattern of its own. Sliding one pattern about shows as a texture that moves.
uvec3 scramble(uvec3 v){ v = v*1664525u+1013904223u; v.x+=v.y*v.z; v.y+=v.z*v.x; v.z+=v.x*v.y; v ^= v>>16u; v.x+=v.y*v.z; v.y+=v.z*v.x; v.z+=v.x*v.y; return v; }
vec3 speckle(ivec2 i, uint k){ return vec3(scramble(uvec3(uvec2(i), k)) >> 8u)/16777215.; }
vec3 clumps(vec2 p, uint k){ ivec2 i=ivec2(floor(p)); vec2 f=fract(p); f=f*f*(3.-2.*f);
  return mix(mix(speckle(i,k),speckle(i+ivec2(1,0),k),f.x), mix(speckle(i+ivec2(0,1),k),speckle(i+ivec2(1,1),k),f.x), f.y)-.5; }
float fbm(vec2 p){ return .5*noise(p)+.27*noise(p*2.1+7.)+.15*noise(p*4.3+3.)+.08*noise(p*9.1+1.); }
float box(vec2 p, vec2 b, float r){ vec2 q=abs(p)-b+r; return length(max(q,0.))+min(max(q.x,q.y),0.)-r; }

void main(){
  float H = res.y;
  vec2 p = gl_FragCoord.xy - .5*res - jolt;
  float c = cos(tilt), s = sin(tilt);
  vec2 q = mat2(c,-s,s,c)*(p - offset);
  vec2 rel = p/gateHalf;
  float r2 = dot(rel, rel);

  // The lens is a little softer towards the corners.
  float b = blur + H*(.00055 + .0012*film)*r2;
  vec3 light = vec3(1.);
  float scratch = 0.;
  if (hasSlide > .5) {
    float lod = max(0., log2(max(b*.75, 1e-3)));
    vec3 sum = vec3(0.); float dark = 0.;
    vec2 ca = rel*H*.00035;                       // faint colour fringing
    for (int i=0; i<14; i++) {
      float a = float(i)*2.39996, d = sqrt((float(i)+.5)/14.)*b;
      vec2 o = q + weave + d*vec2(cos(a), sin(a));
      vec2 uv = o/(2.*halfSize)+.5, du = ca/(2.*halfSize);
      uv.y = 1.-uv.y; du.y = -du.y;
      sum += vec3(textureLod(photo,uv-du,lod).r, textureLod(photo,uv,lod).g, textureLod(photo,uv+du,lod).b);
      if (film > .5) uv = fract(uv*vec2(hash(vec2(frameSeed,3.))<.5?-1.:1., hash(vec2(frameSeed,5.))<.5?-1.:1.)
        + vec2(hash(vec2(frameSeed,7.)), hash(vec2(frameSeed,9.))));   // new dust on every film frame
      vec2 t = clamp(uv, .002, .998)*vec2(1.,.5);  // top half: dust, bottom half: scratches
      dark += textureLod(slideDirt, t, lod*.7).r;
      scratch += textureLod(slideDirt, t+vec2(0.,.5), lod*.7).r;
    }
    light = sum/14.;
    scratch = scratch/14.*(film > .5 ? dirt : scratches);
    float grain = noise(q*1.1*1080./H+seed)+noise(q*.6*1080./H-seed)-1.;
    light += grain*(film > .5 ? 0. : .035)*(1.-.6*abs(2.*light-1.));
    if (film > .5) {
      // Faded small-gauge stock: less colour, lifted warm shadows, soft highlights, coarse moving grain.
      float y = dot(light, vec3(.3,.59,.11));
      light = mix(vec3(y), light, .82);
      light = mix(light, light*light*(3.-2.*light), .35);
      light = vec3(.055,.038,.030) + light*vec3(1.08,1.03,.94);
      if (grit > 0.) {
        // Fine grain and its clumps, each laid at another angle on every frame, so that no grid is seen either.
        uint k = floatBitsToUint(frameSeed);
        vec3 any = speckle(ivec2(7, 9), k)*6.2832;
        vec2 gp = (q+weave)*1080./H, fine = gp*mat2(cos(any.x),-sin(any.x),sin(any.x),cos(any.x)), wide = gp*mat2(cos(any.y),-sin(any.y),sin(any.y),cos(any.y));
        vec3 g3 = clumps(fine*.45 + any.yz, k) + .8*clumps(wide*.24 + any.zx, k+1u).g;
        light += (g3*.6 + .4*g3.g)*.10*grit*(1.-.55*y);
      }
      // Scratches run the length of the film, so they stand still while the picture moves.
      float x = q.x/(2.*halfSize.x)+.5, v = q.y/H;
      for (int i=0; i<3; i++) {
        float lx = i==0 ? lines.x : i==1 ? lines.y : lines.z;
        if (lx < 0.) continue;
        float w = 1.-smoothstep(.0, .0011, abs(x - lx - .0012*noise(vec2(v*5., frameSeed+float(i)))));
        w *= smoothstep(.25,.6,noise(vec2(v*4.+frameSeed*7., float(i)*9.)));
        light = mix(light, i==1 ? vec3(.05,.03,.02) : vec3(1.,.95,.82), w*.45*min(1.4,scratches));
      }
    }
    light *= 1.-min(1., dirt)*(1.-dark/14.);
    if (veil > 0.) {
      // Fogged film: orange creeps in from one side, then everything burns out to white.
      vec2 n = q/(2.*halfSize);
      float side = leak < .5 ? n.x+.5 : .5-n.x;
      float fog = clamp(veil*2.1 - side*1.1 + (fbm(n*2.6+leak*40.)-.5)*.9*(1.-veil), 0., 1.);
      light = 1.-(1.-min(light,1.))*(1.-fog*vec3(1.,.62,.24));
      light = mix(light, vec3(1.,.96,.86), smoothstep(.55, 1., veil));
    }
    light = mix(light, vec3(1.,.97,.88), clamp(scratch,0.,1.)*.75);
    light = .012+1.1*light;                        // film never gets fully black
    light = min(light, 1.);
  }

  // Window of the slide mount: rounded, soft, a bit ragged, with an orange fringe.
  vec2 window = hasSlide > .5 ? halfSize : gateHalf;
  vec2 e = hasSlide > .5 ? q : p - offset;
  float ds = hasSlide > .5 ? seed : 3.;
  float rag = (fbm(e/H*14.+ds)-.5)*.0050 + (fbm(e/H*90.+ds)-.5)*.0022;
  float sd = box(e, window, H*(.038+.022*film)) + rag*H*edges*1.1 + H*.002;
  float soft = H*(.0012+.0028*min(1.6,edges)+.0035*film) + b;
  vec3 fr = H*vec3(-.0009, .0001, .0010);
  vec3 mask = 1.-smoothstep(-soft, soft, vec3(sd)+fr);
  float grime = smoothstep(-H*.030, 0., sd)*smoothstep(.38,.85,fbm(e/H*30.-ds));
  light *= 1.-grime*.42*min(1.5,edges);
  light *= mix(vec3(1.), vec3(1.,.86,.68), smoothstep(-H*.012, 0., sd)*.5);

  // The gate itself never moves, so a slide disappears behind its edge.
  if (open < 1.) mask *= 1.-smoothstep(-H*.004, H*.004, box(p, gateHalf, H*.03));

  vec2 guv = rel*.5+.5;
  light *= 1.-min(1.,dirt)*(1.-.35*film)*(1.-texture(gateDirt, vec2(guv.x,1.-guv.y)).r);

  // Condenser hot spot and tungsten colour.
  light *= 1.-(.17+.08*film)*r2;
  light *= mix(vec3(1.), vec3(1.,.90,.72), warm);
  vec3 col = light*mask*lamp;

  // Stray light around the picture.
  float out_ = max(box(p, gateHalf, H*.04), 0.)/H;
  col += vec3(.020,.014,.008)*exp(-out_*14.)*open*lamp;
  col += (hash(gl_FragCoord.xy)-.5)/255.;
  color = vec4(col, 1.);
}`;

function rngFrom(str) {
  let h = 2166136261;
  for (const ch of str) h = Math.imul(h ^ ch.codePointAt(0), 16777619);
  return () => {
    h = (h + 0x6D2B79F5) | 0;
    let t = Math.imul(h ^ (h >>> 15), 1 | h);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function hair(g, r, x, y, len, width, alpha) {
  let a = r() * Math.PI * 2, bend = (r() - .5) * .05;
  const steps = Math.ceil(len / 4);
  g.lineCap = g.lineJoin = 'round';
  g.lineWidth = width;
  g.strokeStyle = `rgba(0,0,0,${alpha})`;
  g.beginPath(); g.moveTo(x, y);
  for (let i = 0; i < steps; i++) {
    bend = (bend + (r() - .5) * .035) * .985;
    a += bend; x += Math.cos(a) * 4; y += Math.sin(a) * 4;
    g.lineTo(x, y);
  }
  g.stroke();
}

function speck(g, r, x, y, size, alpha) {
  g.fillStyle = `rgba(0,0,0,${alpha})`;
  g.beginPath();
  const n = 7, turn = r() * 6;
  for (let i = 0; i < n; i++) {
    const a = turn + i / n * Math.PI * 2, d = size * (.45 + r() * .75);
    g.lineTo(x + Math.cos(a) * d, y + Math.sin(a) * d);
  }
  g.fill();
}

// Dust and hairs (top half) and scratches (bottom half) that belong to one slide.
function makeSlideDirt(name, w, h) {
  const c = new OffscreenCanvas(w, h * 2), g = c.getContext('2d'), r = rngFrom(name);
  const u = Math.max(w, h) / 1500;
  g.fillStyle = '#fff'; g.fillRect(0, 0, w, h);
  g.fillStyle = '#000'; g.fillRect(0, h, w, h);
  const wear = .55 + r() * .9;                    // some slides had a harder life

  g.save(); g.beginPath(); g.rect(0, 0, w, h); g.clip();
  for (let i = 0; i < 70 * wear; i++) speck(g, r, r() * w, r() * h, (.5 + r() ** 5 * 3.2) * u, .3 + r() * .5);
  for (let i = 0; i < 3 * wear; i++) hair(g, r, r() * w, r() * h, (40 + r() * 190) * u, (.9 + r() * .9) * u, .45 + r() * .35);
  for (let i = 0; i < 9 * wear; i++) hair(g, r, r() * w, r() * h, (8 + r() * 26) * u, (.8 + r()) * u, .4 + r() * .4);
  for (let i = 0; i < 14; i++) {                  // lint caught on the mount
    const t = r(), side = Math.floor(r() * 4), m = 5 * u;
    hair(g, r, side < 2 ? t * w : side === 2 ? m : w - m, side > 1 ? t * h : side ? m : h - m,
      (12 + r() * 50) * u, (1 + r()) * u, .5 + r() * .35);
  }
  g.restore();

  g.save(); g.beginPath(); g.rect(0, h, w, h); g.clip(); g.lineCap = 'round';
  for (let i = 0; i < 5 * wear; i++) {
    // Slides get scratched by going in and out, so most scratches run sideways.
    let x = r() * w, y = h + r() * h, a = (r() - .5) * (r() < .75 ? .25 : 3);
    const n = 10 + r() * 45, base = .2 + r() * .5;
    g.lineWidth = (.6 + r() * .7) * u;
    for (let k = 0; k < n; k++) {
      const nx = x + Math.cos(a) * 9 * u, ny = y + Math.sin(a) * 9 * u;
      if (r() > .18) {
        g.strokeStyle = `rgba(255,255,255,${base * Math.sin(Math.PI * (k + 1) / (n + 1)) * (.5 + r() * .5)})`;
        g.beginPath(); g.moveTo(x, y); g.lineTo(nx, ny); g.stroke();
      }
      x = nx; y = ny; a += (r() - .5) * .02;
    }
  }
  for (let i = 0; i < 12 * wear; i++) {
    g.fillStyle = `rgba(255,255,255,${.3 + r() * .5})`;
    g.beginPath(); g.arc(r() * w, h + r() * h, (.4 + r() * .8) * u, 0, 7); g.fill();
  }
  g.restore();
  return c;
}

// Marks for film. The shader throws them somewhere else on every frame, so there are few.
function makeFilmDirt() {
  const w = 1200, h = 900, c = new OffscreenCanvas(w, h * 2), g = c.getContext('2d'), r = rngFrom('8mm');
  g.fillStyle = '#fff'; g.fillRect(0, 0, w, h);
  g.fillStyle = '#000'; g.fillRect(0, h, w, h);
  g.save(); g.beginPath(); g.rect(0, 0, w, h); g.clip();
  for (let i = 0; i < 13; i++) speck(g, r, r() * w, r() * h, 1 + r() ** 4 * 7, .4 + r() * .45);
  hair(g, r, w * .3, h * .4, 95, 1.8, .6);
  hair(g, r, w * .7, h * .7, 38, 1.6, .6);
  g.restore();
  for (let i = 0; i < 9; i++) {
    g.fillStyle = `rgba(255,255,255,${.4 + r() * .6})`;
    g.beginPath(); g.ellipse(r() * w, h + 20 + r() * (h - 40), 1 + r() * 2.2, 1 + r() * 4, r(), 0, 7); g.fill();
  }
  return c;
}

// Out of focus, by so many pixels. Without a blur filter, as in WebKit, each mark is drawn off the canvas and only its shadow falls on it.
function blurred(g, px, draw) {
  if ('filter' in g) { g.filter = `blur(${px}px)`; draw(); return; }
  const far = g.canvas.width * 2;
  g.save();
  g.shadowColor = '#000'; g.shadowBlur = 2 * px; g.shadowOffsetX = far;
  g.translate(-far, 0);
  draw();
  g.restore();
}

// Dust on the projector's own glass: out of focus, and the same behind every slide.
function makeGateDirt(w, h) {
  const c = new OffscreenCanvas(w, h), g = c.getContext('2d'), r = rngFrom('Rollei P35A');
  const u = w / 1500;
  g.fillStyle = '#fff'; g.fillRect(0, 0, w, h);
  blurred(g, 9 * u, () => { for (let i = 0; i < 16; i++) speck(g, r, r() * w, r() * h, (6 + r() * 16) * u, .05 + r() * .07); });
  blurred(g, 3.5 * u, () => { for (let i = 0; i < 4; i++) hair(g, r, r() * w, r() * h, (60 + r() * 160) * u, 4 * u, .16); });
  blurred(g, .9 * u, () => {
    hair(g, r, w * .71, h * .985, 85 * u, 1.7 * u, .7);
    hair(g, r, w * .015, h * .3, 55 * u, 1.5 * u, .6);
    for (let i = 0; i < 9; i++) speck(g, r, r() * w, r() * h, (1 + r() * 1.6) * u, .45);
  });
  return c;
}

class Renderer {
  constructor(canvas, keep = false) {              // keep: the drawing can be read later, not only at once
    this.canvas = canvas;
    const gl = this.gl = canvas.getContext('webgl2', { alpha: false, antialias: false, powerPreference: 'high-performance', preserveDrawingBuffer: keep });
    if (!gl) throw new Error('WebGL2 no disponible');
    const prog = gl.createProgram();
    for (const [type, src] of [[gl.VERTEX_SHADER, '#version 300 es\nvoid main(){vec2 p=vec2((gl_VertexID<<1)&2,gl_VertexID&2);gl_Position=vec4(p*2.-1.,0,1);}'], [gl.FRAGMENT_SHADER, FRAG]]) {
      const sh = gl.createShader(type);
      gl.shaderSource(sh, src); gl.compileShader(sh);
      if (!gl.getShaderParameter(sh, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(sh));
      gl.attachShader(prog, sh);
    }
    gl.linkProgram(prog); gl.useProgram(prog);
    this.u = {};
    for (let i = 0; i < gl.getProgramParameter(prog, gl.ACTIVE_UNIFORMS); i++) {
      const n = gl.getActiveUniform(prog, i).name; this.u[n] = gl.getUniformLocation(prog, n);
    }
    this.maxTex = gl.getParameter(gl.MAX_TEXTURE_SIZE);
    this.tex = ['photo', 'slideDirt', 'gateDirt'].map((n, i) => {
      gl.uniform1i(this.u[n], i);
      const t = gl.createTexture();
      gl.activeTexture(gl.TEXTURE0 + i); gl.bindTexture(gl.TEXTURE_2D, t);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 1, 1, 0, gl.RGBA, gl.UNSIGNED_BYTE, new Uint8Array([255, 255, 255, 255]));
      gl.generateMipmap(gl.TEXTURE_2D);
      return t;
    });
    this.slide = null;
    this.upload(2, makeGateDirt(1500, 1000));
    this.resize();
  }
  upload(unit, source) {
    const gl = this.gl;
    gl.activeTexture(gl.TEXTURE0 + unit);
    gl.bindTexture(gl.TEXTURE_2D, this.tex[unit]);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, source);
    gl.generateMipmap(gl.TEXTURE_2D);
  }
  resize() {
    if (!this.canvas.isConnected) return;           // the one for a television has its size already
    const d = this.canvas.ownerDocument.defaultView?.devicePixelRatio || 1;      // each screen has its own
    const w = Math.max(1, Math.round(this.canvas.clientWidth * d)), h = Math.max(1, Math.round(this.canvas.clientHeight * d));
    if (this.canvas.width !== w || this.canvas.height !== h) { this.canvas.width = w; this.canvas.height = h; }
  }
  // Largest window of a given shape that fits on the wall, as half sizes.
  fit(aspect, { width, height } = this.canvas) {
    const W = width * .965, H = height * .955;
    const h = Math.min(H, W / aspect);
    return [h * aspect / 2, h / 2];
  }
  // The picture of the film that is in the gate right now.
  filmFrame(source) {
    this.upload(0, source);
  }
  // slide: {bitmap, dirt, name, film} or null for the empty gate
  setSlide(slide) {
    this.slide = slide;
    if (!slide) return;
    this.upload(0, slide.bitmap);
    this.upload(1, slide.film ? (this.filmDirt ??= makeFilmDirt()) : slide.dirt);
    const r = rngFrom('mount' + slide.name);
    this.tilt = slide.film ? 0 : (r() - .5) * .011;
    this.seed = r() * 40;
  }
  draw(s) {
    const { gl, u, canvas, slide } = this;
    const H = canvas.height;
    const half = this.fit(slide ? slide.bitmap.width / slide.bitmap.height : 1.5);
    const film = slide && slide.film ? 1 : 0;
    const gate = slide && !film ? [half[0] * 1.012, half[1] * 1.012] : half;
    gl.viewport(0, 0, canvas.width, H);
    gl.uniform2f(u.res, canvas.width, H);
    gl.uniform2f(u.halfSize, half[0], half[1]);
    gl.uniform2f(u.gateHalf, gate[0], gate[1]);
    gl.uniform2f(u.offset, s.slideX * 2 * gate[0], 0);
    gl.uniform2f(u.jolt, s.joltX * H, s.joltY * H);
    gl.uniform1f(u.tilt, slide ? this.tilt : 0);
    gl.uniform1f(u.seed, slide ? this.seed : 0);
    gl.uniform1f(u.blur, H * (.0005 + s.defocus * .011));
    gl.uniform1f(u.open, Math.max(0, 1 - Math.abs(s.slideX)));
    gl.uniform1f(u.lamp, s.lamp);
    gl.uniform1f(u.warm, s.warm);
    gl.uniform1f(u.dirt, s.dirt);
    gl.uniform1f(u.scratches, s.scratches);
    gl.uniform1f(u.edges, s.edges);
    gl.uniform1f(u.grit, s.grain);
    gl.uniform1f(u.hasSlide, slide ? 1 : 0);
    gl.uniform1f(u.film, film);
    gl.uniform1f(u.veil, film ? s.veil || 0 : 0);
    gl.uniform1f(u.leak, film ? s.film.leak || 0 : 0);
    gl.uniform1f(u.frameSeed, film ? s.film.seed : 0);
    gl.uniform2f(u.weave, film ? s.film.x * H : 0, film ? s.film.y * H : 0);
    gl.uniform3fv(u.lines, film ? s.film.lines : [-1, -1, -1]);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
  }
}
