'use strict';
// Tells the time some 30 times a second. Unlike timers, sound never slows down when the window is behind another one.
registerProcessor('clock', class extends AudioWorkletProcessor {
  constructor() { super(); this.n = 0; }
  process() {
    if (++this.n >= 12) { this.n = 0; this.port.postMessage(0); }      // in turns of 128 samples
    return true;
  }
});
