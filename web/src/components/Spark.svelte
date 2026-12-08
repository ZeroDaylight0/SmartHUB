<script>
  // Lightweight canvas sparkline: no chart library for the overview cards.
  import { view } from '../lib/view.svelte.js';

  let { data = [], color = '#a98bff', height = 42 } = $props();
  let canvas = $state();
  let w = $state(0);

  $effect(() => {
    // redraw on new size and on a new pixel ratio (browser zoom, another monitor)
    const dpr = view.dpr;
    if (!canvas || !w) return;
    canvas.width = Math.round(w * dpr);
    canvas.height = Math.round(height * dpr);
    const ctx = canvas.getContext('2d');
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, height);
    if (!data || data.length < 2) return;
    let t0 = data[0][0], t1 = data[data.length - 1][0];
    let lo = Infinity, hi = -Infinity;
    for (const [, v] of data) { if (v < lo) lo = v; if (v > hi) hi = v; }
    if (hi === lo) { hi += 1; lo -= 1; }
    const pad = (hi - lo) * 0.12;
    lo -= pad; hi += pad;
    const x = (t) => ((t - t0) / (t1 - t0 || 1)) * w;
    const y = (v) => height - ((v - lo) / (hi - lo)) * height;
    ctx.beginPath();
    data.forEach(([t, v], i) => (i ? ctx.lineTo(x(t), y(v)) : ctx.moveTo(x(t), y(v))));
    ctx.strokeStyle = color;
    ctx.lineWidth = 1.6;
    ctx.lineJoin = 'round';
    ctx.stroke();
    ctx.lineTo(w, height);
    ctx.lineTo(0, height);
    ctx.closePath();
    const g = ctx.createLinearGradient(0, 0, 0, height);
    g.addColorStop(0, color + '40');
    g.addColorStop(1, color + '00');
    ctx.fillStyle = g;
    ctx.fill();
  });
</script>

<div class="spark" bind:clientWidth={w} style="height:{height}px">
  <canvas bind:this={canvas}></canvas>
</div>

<style>
  /* the canvas is taken out of the flow, so it never holds its card wider than the grid cell
     (that is what pushed cards over each other after a zoom change) */
  .spark { position: relative; width: 100%; min-width: 0; overflow: hidden; }
  canvas { position: absolute; inset: 0; width: 100%; height: 100%; display: block; }
</style>
