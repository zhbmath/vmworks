/* vmworks 轻量终端模拟器：支持常用 ANSI 序列、256 色、中日韩宽字符与窗口尺寸自适应 */
(function () {
  'use strict';

  const ANSI16 = [
    '#2e3436', '#cc0000', '#4e9a06', '#c4a000', '#3465a4', '#75507b', '#06989a', '#d3d7cf',
    '#555753', '#ef2929', '#8ae234', '#fce94f', '#729fcf', '#ad7fa8', '#34e2e2', '#eeeeec',
  ];

  function color256(n) {
    if (n < 0) n = 0;
    if (n < 16) return ANSI16[n];
    if (n < 232) {
      n -= 16;
      const r = Math.floor(n / 36);
      const g = Math.floor((n % 36) / 6);
      const b = n % 6;
      const f = (v) => (v === 0 ? 0 : 55 + v * 40);
      return 'rgb(' + f(r) + ',' + f(g) + ',' + f(b) + ')';
    }
    const v = 8 + (n - 232) * 10;
    return 'rgb(' + v + ',' + v + ',' + v + ')';
  }

  function widthOf(cp) {
    if (cp === 0x200b || (cp >= 0x0300 && cp <= 0x036f)) return 0;
    if (
      (cp >= 0x1100 && cp <= 0x115f) ||
      (cp >= 0x2e80 && cp <= 0xa4cf) ||
      (cp >= 0xac00 && cp <= 0xd7a3) ||
      (cp >= 0xf900 && cp <= 0xfaff) ||
      (cp >= 0xfe30 && cp <= 0xfe6f) ||
      (cp >= 0xff00 && cp <= 0xff60) ||
      (cp >= 0xffe0 && cp <= 0xffe6) ||
      (cp >= 0x1f300 && cp <= 0x1f64f) ||
      (cp >= 0x1f900 && cp <= 0x1f9ff) ||
      (cp >= 0x20000 && cp <= 0x2fffd)
    ) {
      return 2;
    }
    return 1;
  }

  function esc(s) {
    return s.replace(/[&<>]/g, (c) => (c === '&' ? '&amp;' : c === '<' ? '&lt;' : '&gt;'));
  }

  function blankCell() {
    return { c: ' ', fg: null, bg: null, bold: false, dim: false, italic: false, underline: false, inverse: false, cont: false };
  }

  function blankRow(cols) {
    const row = new Array(cols);
    for (let i = 0; i < cols; i++) row[i] = blankCell();
    return row;
  }

  function defaultStyle() {
    return { fg: null, bg: null, bold: false, dim: false, italic: false, underline: false, inverse: false };
  }

  class Term {
    constructor(el, opts) {
      this.el = el;
      this.opts = opts || {};
      this.cols = 80;
      this.rows = 24;
      this.x = 0;
      this.y = 0;
      this.cur = defaultStyle();
      this.cursorVisible = true;
      this.buf = '';
      this.decoder = new TextDecoder('utf-8');
      this.raf = 0;
      this.lineH = 17.5;
      this.charW = 7.8;

      this.bodyEl = document.createElement('div');
      this.bodyEl.className = 'term-body';
      this.historyEl = document.createElement('div');
      this.screenEl = document.createElement('div');
      this.screenEl.className = 'term-screen';
      this.cursorEl = document.createElement('div');
      this.cursorEl.className = 'term-cursor';
      this.meterEl = document.createElement('span');
      this.meterEl.style.visibility = 'hidden';
      this.meterEl.style.position = 'absolute';
      this.meterEl.style.whiteSpace = 'pre';
      this.meterEl.textContent = 'M'.repeat(40);

      this.inputEl = document.createElement('textarea');
      this.inputEl.className = 'term-input';
      this.inputEl.setAttribute('autocapitalize', 'off');
      this.inputEl.setAttribute('autocomplete', 'off');
      this.inputEl.setAttribute('spellcheck', 'false');

      this.bodyEl.appendChild(this.historyEl);
      this.bodyEl.appendChild(this.screenEl);
      this.screenEl.appendChild(this.cursorEl);
      this.bodyEl.appendChild(this.meterEl);
      this.bodyEl.appendChild(this.inputEl);
      el.classList.add('term-host');
      el.textContent = '';
      el.appendChild(this.bodyEl);
      if (!el.style.position) el.style.position = 'relative';

      this.screen = [];
      for (let i = 0; i < this.rows; i++) this.screen.push(blankRow(this.cols));

      this.bindInput();
      this.measure();
      this.paint();
      this._onResize = () => this.fit();
      window.addEventListener('resize', this._onResize);
    }

    measure() {
      this.meterEl.style.font = getComputedStyle(this.bodyEl).font;
      this.charW = this.meterEl.getBoundingClientRect().width / 40 || 7.8;
      const probe = document.createElement('span');
      probe.style.font = getComputedStyle(this.bodyEl).font;
      probe.textContent = 'M';
      probe.style.lineHeight = '1.35';
      probe.style.display = 'block';
      probe.style.height = '1.35em';
      document.body.appendChild(probe);
      this.lineH = probe.getBoundingClientRect().height || 17.5;
      probe.remove();
    }

    fit() {
      this.measure();
      const rect = this.bodyEl.getBoundingClientRect();
      const cols = Math.max(20, Math.floor((rect.width - 26) / this.charW));
      const rows = Math.max(6, Math.floor((rect.height - 22) / this.lineH));
      if (cols !== this.cols || rows !== this.rows) {
        this.resize(cols, rows);
        if (this.opts.onResize) this.opts.onResize(cols, rows);
      }
    }

    resize(cols, rows) {
      for (const row of this.screen) {
        if (row.length > cols) row.length = cols;
        while (row.length < cols) row.push(blankCell());
      }
      while (this.screen.length > rows) this.screen.pop();
      while (this.screen.length < rows) this.screen.push(blankRow(cols));
      this.cols = cols;
      this.rows = rows;
      if (this.x >= cols) this.x = cols - 1;
      if (this.y >= rows) this.y = rows - 1;
      this.dirty = true;
      this.schedulePaint();
    }

    focus() {
      try {
        this.inputEl.focus({ preventScroll: true });
      } catch (e) {
        this.inputEl.focus();
      }
    }

    dispose() {
      window.removeEventListener('resize', this._onResize);
      if (this.raf) cancelAnimationFrame(this.raf);
      this.el.textContent = '';
    }

    /* ---------- 写入 ---------- */

    write(data) {
      let text;
      if (typeof data === 'string') text = data;
      else text = this.decoder.decode(data instanceof Uint8Array ? data : new Uint8Array(data), { stream: true });
      if (!text) return;
      this.feed(text);
    }

    feed(text) {
      this.buf += text;
      if (this.buf.length > 400000) this.buf = this.buf.slice(-200000);
      let i = 0;
      while (i < this.buf.length) {
        const ch = this.buf[i];
        if (ch === '\x1b') {
          const used = this.escapeAt(this.buf, i);
          if (used === 0) break;
          i += used;
          continue;
        }
        i += this.glyphAt(this.buf, i);
      }
      this.buf = this.buf.slice(i);
      this.schedulePaint();
    }

    glyphAt(buf, i) {
      const code = buf.charCodeAt(i);
      if (code < 0x20) {
        switch (code) {
          case 0x0a:
          case 0x0b:
          case 0x0c:
            this.newline();
            break;
          case 0x0d:
            this.x = 0;
            break;
          case 0x08:
            if (this.x > 0) this.x--;
            break;
          case 0x09:
            this.x = Math.min(this.cols - 1, (Math.floor(this.x / 8) + 1) * 8);
            break;
          default:
            break;
        }
        this.dirty = true;
        return 1;
      }
      const cp = buf.codePointAt(i);
      const len = cp > 0xffff ? 2 : 1;
      const w = widthOf(cp);
      if (w === 0) return len;
      if (this.x + w > this.cols) {
        this.x = 0;
        this.newline();
      }
      const ch = String.fromCodePoint(cp);
      const cell = Object.assign({}, this.cur, { c: ch, cont: false });
      this.screen[this.y][this.x] = cell;
      if (w === 2 && this.x + 1 < this.cols) {
        this.screen[this.y][this.x + 1] = Object.assign(blankCell(), { cont: true });
      }
      this.x += w;
      this.dirty = true;
      return len;
    }

    newline() {
      if (this.y === this.rows - 1) {
        this.scrollUp();
      } else {
        this.y++;
      }
      this.x = 0;
    }

    scrollUp() {
      const row = this.screen.shift();
      this.screen.push(blankRow(this.cols));
      if (row) {
        const div = document.createElement('div');
        div.innerHTML = this.rowHTML(row);
        this.historyEl.appendChild(div);
        while (this.historyEl.childNodes.length > 2000) {
          this.historyEl.removeChild(this.historyEl.firstChild);
        }
      }
    }

    clearAll() {
      this.screen = [];
      for (let i = 0; i < this.rows; i++) this.screen.push(blankRow(this.cols));
      this.x = 0;
      this.y = 0;
      this.cur = defaultStyle();
      this.dirty = true;
    }

    /* ---------- 转义序列 ---------- */

    escapeAt(buf, i) {
      const next = buf[i + 1];
      if (next === undefined) return 0;
      if (next === '[') {
        for (let j = i + 2; j < buf.length; j++) {
          const c = buf.charCodeAt(j);
          if (c >= 0x40 && c <= 0x7e) {
            this.csi(buf.slice(i + 2, j), buf[j]);
            return j - i + 1;
          }
        }
        return 0;
      }
      if (next === ']' || next === 'P' || next === '^' || next === '_') {
        for (let j = i + 2; j < buf.length; j++) {
          if (buf[j] === '\x07') return j - i + 1;
          if (buf[j] === '\x1b' && buf[j + 1] === '\\') return j - i + 2;
        }
        return 0;
      }
      if (next === '(' || next === ')' || next === '*' || next === '+') return 3;
      if (next === 'M') {
        if (this.y > 0) this.y--;
        return 2;
      }
      if (next === 'c') {
        this.clearAll();
        return 2;
      }
      return 2;
    }

    csi(params, final) {
      let body = params;
      let priv = '';
      if (body.startsWith('?')) {
        priv = '?';
        body = body.slice(1);
      } else if (body.startsWith('>')) {
        priv = '>';
        body = body.slice(1);
      }
      const args = body === '' ? [] : body.split(';').map((v) => (v === '' ? 0 : parseInt(v, 10) || 0));
      const p = (idx, def) => (args[idx] === undefined || args[idx] === 0 ? def : args[idx]);

      switch (final) {
        case 'm':
          this.sgr(body);
          break;
        case 'H':
        case 'f':
          this.y = Math.min(this.rows - 1, Math.max(0, p(0, 1) - 1));
          this.x = Math.min(this.cols - 1, Math.max(0, p(1, 1) - 1));
          break;
        case 'A':
          this.y = Math.max(0, this.y - p(0, 1));
          break;
        case 'B':
          this.y = Math.min(this.rows - 1, this.y + p(0, 1));
          break;
        case 'C':
          this.x = Math.min(this.cols - 1, this.x + p(0, 1));
          break;
        case 'D':
          this.x = Math.max(0, this.x - p(0, 1));
          break;
        case 'G':
          this.x = Math.min(this.cols - 1, Math.max(0, p(0, 1) - 1));
          break;
        case 'd':
          this.y = Math.min(this.rows - 1, Math.max(0, p(0, 1) - 1));
          break;
        case 'J':
          this.eraseDisplay(args[0] || 0);
          break;
        case 'K':
          this.eraseLine(args[0] || 0);
          break;
        case 'L':
          for (let n = p(0, 1); n > 0; n--) this.screen.splice(this.y, 0, blankRow(this.cols));
          this.screen.length = this.rows;
          break;
        case 'M':
          for (let n = p(0, 1); n > 0; n--) this.screen.splice(this.y, 1);
          while (this.screen.length < this.rows) this.screen.push(blankRow(this.cols));
          break;
        case 'P':
          this.screen[this.y].splice(this.x, p(0, 1));
          while (this.screen[this.y].length < this.cols) this.screen[this.y].push(blankCell());
          break;
        case '@':
          for (let n = p(0, 1); n > 0; n--) this.screen[this.y].splice(this.x, 0, blankCell());
          this.screen[this.y].length = this.cols;
          break;
        case 'X':
          for (let n = p(0, 1); n > 0 && this.x + n <= this.cols; n--) {
            this.screen[this.y][this.x + n - 1] = blankCell();
          }
          break;
        case 'S':
          for (let n = p(0, 1); n > 0; n--) this.scrollUp();
          break;
        case 'T':
          for (let n = p(0, 1); n > 0; n--) {
            this.screen.pop();
            this.screen.unshift(blankRow(this.cols));
          }
          break;
        case 'h':
        case 'l':
          if (priv === '?') {
            const on = final === 'h';
            for (const a of args) {
              if (a === 25) this.cursorVisible = on;
              if (a === 1049 || a === 1047 || a === 47) {
                if (on) this.clearAll();
              }
            }
          }
          break;
        default:
          break;
      }
      this.dirty = true;
    }

    sgr(body) {
      const parts = body === '' ? ['0'] : body.split(';');
      const args = [];
      for (const part of parts) {
        if (part.indexOf(':') >= 0) {
          for (const sub of part.split(':')) args.push(sub === '' ? 0 : parseInt(sub, 10) || 0);
        } else {
          args.push(part === '' ? 0 : parseInt(part, 10) || 0);
        }
      }
      for (let i = 0; i < args.length; i++) {
        const a = args[i];
        if (a === 0) this.cur = defaultStyle();
        else if (a === 1) this.cur.bold = true;
        else if (a === 2) this.cur.dim = true;
        else if (a === 3) this.cur.italic = true;
        else if (a === 4) this.cur.underline = true;
        else if (a === 7) this.cur.inverse = true;
        else if (a === 22) {
          this.cur.bold = false;
          this.cur.dim = false;
        } else if (a === 23) this.cur.italic = false;
        else if (a === 24) this.cur.underline = false;
        else if (a === 27) this.cur.inverse = false;
        else if (a >= 30 && a <= 37) this.cur.fg = ANSI16[a - 30];
        else if (a === 39) this.cur.fg = null;
        else if (a >= 40 && a <= 47) this.cur.bg = ANSI16[a - 40];
        else if (a === 49) this.cur.bg = null;
        else if (a >= 90 && a <= 97) this.cur.fg = ANSI16[a - 90 + 8];
        else if (a >= 100 && a <= 107) this.cur.bg = ANSI16[a - 100 + 8];
        else if (a === 38 || a === 48) {
          const key = a === 38 ? 'fg' : 'bg';
          if (args[i + 1] === 5) {
            this.cur[key] = color256(args[i + 2]);
            i += 2;
          } else if (args[i + 1] === 2) {
            this.cur[key] = 'rgb(' + (args[i + 2] || 0) + ',' + (args[i + 3] || 0) + ',' + (args[i + 4] || 0) + ')';
            i += 4;
          }
        }
      }
    }

    eraseDisplay(mode) {
      if (mode === 0) {
        this.eraseLine(0);
        for (let y = this.y + 1; y < this.rows; y++) this.screen[y] = blankRow(this.cols);
      } else if (mode === 1) {
        this.eraseLine(1);
        for (let y = 0; y < this.y; y++) this.screen[y] = blankRow(this.cols);
      } else {
        for (let y = 0; y < this.rows; y++) this.screen[y] = blankRow(this.cols);
        this.historyEl.textContent = '';
        if (mode === 3) this.x = 0;
      }
    }

    eraseLine(mode) {
      const row = this.screen[this.y];
      if (!row) return;
      if (mode === 0) {
        for (let x = this.x; x < this.cols; x++) row[x] = blankCell();
      } else if (mode === 1) {
        for (let x = 0; x <= this.x && x < this.cols; x++) row[x] = blankCell();
      } else {
        this.screen[this.y] = blankRow(this.cols);
      }
    }

    /* ---------- 渲染 ---------- */

    cellCSS(cell) {
      let fg = cell.fg;
      let bg = cell.bg;
      if (cell.inverse) {
        const tmp = fg;
        fg = bg || '#0b0f16';
        bg = tmp || '#d6e4f5';
      }
      let style = '';
      if (fg) style += 'color:' + fg + ';';
      if (bg) style += 'background:' + bg + ';';
      if (cell.bold) style += 'font-weight:700;';
      if (cell.italic) style += 'font-style:italic;';
      if (cell.dim) style += 'opacity:.65;';
      if (cell.underline) style += 'text-decoration:underline;';
      return style;
    }

    rowHTML(row) {
      let html = '';
      let open = false;
      let current = null;
      let buf = '';
      const flush = () => {
        if (buf === '') return;
        if (current) html += '<span style="' + current + '">' + esc(buf) + '</span>';
        else html += esc(buf);
        buf = '';
      };
      for (let x = 0; x < row.length; x++) {
        const cell = row[x];
        if (cell.cont) continue;
        const style = this.cellCSS(cell);
        if (style !== current) {
          flush();
          current = style;
        }
        buf += cell.c;
      }
      flush();
      return html === '' ? '&nbsp;' : html;
    }

    schedulePaint() {
      if (this.raf) return;
      this.raf = requestAnimationFrame(() => {
        this.raf = 0;
        this.paint();
      });
    }

    paint() {
      if (!this.dirty && this.screenEl.childElementCount > 0) {
        this.updateCursor();
        return;
      }
      this.dirty = false;
      let html = '';
      for (let y = 0; y < this.rows; y++) {
        html += '<div class="term-line">' + this.rowHTML(this.screen[y]) + '</div>';
      }
      this.screenEl.innerHTML = html;
      this.screenEl.appendChild(this.cursorEl);
      this.updateCursor();
      this.bodyEl.scrollTop = this.bodyEl.scrollHeight;
    }

    updateCursor() {
      if (!this.cursorVisible) {
        this.cursorEl.style.display = 'none';
        return;
      }
      this.cursorEl.style.display = 'block';
      this.cursorEl.style.left = this.x * this.charW + 'px';
      this.cursorEl.style.top = this.y * this.lineH + 'px';
      this.cursorEl.style.width = Math.max(6, this.charW) + 'px';
      this.cursorEl.style.height = this.lineH + 'px';
    }

    /* ---------- 输入 ---------- */

    send(data) {
      if (this.opts.onData) this.opts.onData(data);
    }

    bindInput() {
      this.bodyEl.addEventListener('mousedown', (e) => {
        e.preventDefault();
        this.focus();
      });

      this.inputEl.addEventListener('keydown', (e) => {
        const seq = keySequence(e);
        if (seq !== null) {
          e.preventDefault();
          this.send(seq);
        }
      });

      this.inputEl.addEventListener('input', () => {
        const v = this.inputEl.value;
        this.inputEl.value = '';
        if (v) this.send(v);
      });

      this.inputEl.addEventListener('compositionend', (e) => {
        if (e.data) this.send(e.data);
        this.inputEl.value = '';
      });

      this.inputEl.addEventListener('paste', (e) => {
        const text = (e.clipboardData || window.clipboardData).getData('text');
        if (text) {
          e.preventDefault();
          this.send(text.replace(/\r?\n/g, '\r'));
        }
      });
    }
  }

  function keySequence(e) {
    const k = e.key;
    if (e.ctrlKey && !e.altKey && !e.metaKey) {
      if (k.length === 1) {
        const code = k.toUpperCase().charCodeAt(0);
        if (code >= 64 && code <= 95) return String.fromCharCode(code - 64);
      }
      if (k === ' ') return '\x00';
    }
    if (e.altKey && k.length === 1) return '\x1b' + k;
    if (e.metaKey) return null;
    switch (k) {
      case 'Enter':
        return '\r';
      case 'Backspace':
        return '\x7f';
      case 'Tab':
        return '\t';
      case 'Escape':
        return '\x1b';
      case 'ArrowUp':
        return '\x1b[A';
      case 'ArrowDown':
        return '\x1b[B';
      case 'ArrowRight':
        return '\x1b[C';
      case 'ArrowLeft':
        return '\x1b[D';
      case 'Home':
        return '\x1b[H';
      case 'End':
        return '\x1b[F';
      case 'Insert':
        return '\x1b[2~';
      case 'Delete':
        return '\x1b[3~';
      case 'PageUp':
        return '\x1b[5~';
      case 'PageDown':
        return '\x1b[6~';
      case 'F1':
        return '\x1bOP';
      case 'F2':
        return '\x1bOQ';
      case 'F3':
        return '\x1bOR';
      case 'F4':
        return '\x1bOS';
      case 'F5':
        return '\x1b[15~';
      case 'F6':
        return '\x1b[17~';
      case 'F7':
        return '\x1b[18~';
      case 'F8':
        return '\x1b[19~';
      case 'F9':
        return '\x1b[20~';
      case 'F10':
        return '\x1b[21~';
      case 'F11':
        return '\x1b[23~';
      case 'F12':
        return '\x1b[24~';
      default:
        return null;
    }
  }

  window.Term = Term;
})();
