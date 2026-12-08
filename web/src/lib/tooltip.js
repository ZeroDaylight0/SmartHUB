// uPlot plugin: the values under the cursor in a rounded bubble right above the pointer.
// Also lets a finger drive the cursor on touch screens.

const pad2 = (n) => String(n).padStart(2, '0');

export function fmtTime(t) {
  const d = new Date(t * 1000);
  return `${pad2(d.getDate())}.${pad2(d.getMonth() + 1)} ${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
}

/**
 * @param {object} o
 * @param {(v:number)=>string} [o.fmt]  value formatter
 * @param {string} [o.unit]             unit after each value
 */
export function tooltipPlugin({ fmt = (v) => v.toFixed(2), unit = '' } = {}) {
  let tip, timeEl, rowsEl, over;

  function init(u) {
    over = u.over;
    tip = document.createElement('div');
    tip.className = 'u-tip';
    timeEl = document.createElement('div');
    timeEl.className = 'u-tip-time';
    rowsEl = document.createElement('div');
    rowsEl.className = 'u-tip-rows';
    tip.append(timeEl, rowsEl);
    over.appendChild(tip);

    // touch: move the cursor with the finger, without scrolling the page sideways
    const touch = (e) => {
      if (e.touches.length !== 1) return;
      const r = over.getBoundingClientRect();
      const t = e.touches[0];
      const left = Math.min(Math.max(t.clientX - r.left, 0), r.width);
      const top = Math.min(Math.max(t.clientY - r.top, 0), r.height);
      u.setCursor({ left, top });
      if (e.cancelable) e.preventDefault();
    };
    over.addEventListener('touchstart', touch, { passive: false });
    over.addEventListener('touchmove', touch, { passive: false });
    over.addEventListener('touchend', () => u.setCursor({ left: -10, top: -10 }));
  }

  function setCursor(u) {
    const { left, top, idx } = u.cursor;
    if (idx == null || left < 0) { tip.classList.remove('show'); return; }

    timeEl.textContent = fmtTime(u.data[0][idx]);
    const rows = [];
    let anchor = null; // the y of the nearest visible point, to sit right above it
    for (let i = 1; i < u.series.length; i++) {
      const s = u.series[i];
      if (!s.show) continue;
      const v = u.data[i][idx];
      if (v == null) continue;
      const y = u.valToPos(v, s.scale || 'y');
      if (anchor == null || Math.abs(y - top) < Math.abs(anchor - top)) anchor = y;
      rows.push(`<div class="u-tip-row"><i style="background:${s._stroke || s.stroke}"></i>` +
        (u.series.length > 2 ? `<span class="u-tip-name">${esc(s.label || '')}</span>` : '') +
        `<b>${fmt(v)}${unit ? ' <small>' + esc(unit) + '</small>' : ''}</b></div>`);
    }
    if (!rows.length) { tip.classList.remove('show'); return; }
    rowsEl.innerHTML = rows.join('');

    // place it centered above the cursor, flip below when there is no room, keep inside the plot
    const w = tip.offsetWidth, h = tip.offsetHeight;
    const W = over.clientWidth;
    const y0 = Math.min(top, anchor ?? top);
    let x = left - w / 2;
    x = Math.max(4 - over.offsetLeft, Math.min(x, W - w));
    let y = y0 - h - 14;
    let below = false;
    if (y < -over.offsetTop + 4) { y = Math.max(top, anchor ?? top) + 16; below = true; }
    tip.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px)`;
    tip.style.setProperty('--arrow', `${Math.round(Math.min(Math.max(left - x, 12), w - 12))}px`);
    tip.classList.toggle('below', below);
    tip.classList.add('show');
  }

  return {
    hooks: {
      init,
      setCursor,
      setSize: (u) => tip && tip.classList.remove('show'),
    },
  };
}

function esc(s) {
  return String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
}
