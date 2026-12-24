'use strict';
// Hands over everything that sounds, in pieces of a hundredth of a second, to be sent to a television. It sounds nowhere else.
const PIECE = 480;
registerProcessor('tap', class extends AudioWorkletProcessor {
  constructor() { super(); this.start(); }
  start() { this.sound = new Float32Array(2 * PIECE); this.n = 0; }
  process([input]) {
    const [left, right = left] = input, size = left ? left.length : 128;
    for (let i = 0; i < size; i++) {
      if (left) { this.sound[this.n] = left[i]; this.sound[PIECE + this.n] = right[i]; }
      if (++this.n === PIECE) {
        this.port.postMessage({ sound: this.sound, end: currentFrame + i + 1 }, [this.sound.buffer]);
        this.start();
      }
    }
    return true;
  }
});
