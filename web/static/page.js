// Visitor pages work as plain forms. This script keeps the reader in place, fills the plan live and tells a frame its height.
(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  let es = null, dirty = false, busy = false;
  const show = async (res, focus) => {
    const doc = new DOMParser().parseFromString(await res.text(), 'text/html'), now = $('#flow'), next = $('#flow', doc);
    if (!next) { location.href = res.url; return; }
    document.title = doc.title; document.documentElement.lang = doc.documentElement.lang; document.documentElement.dir = doc.documentElement.dir;
    now.replaceWith(next);
    if (res.redirected || focus && !res.posted) if (res.url !== location.href) history.replaceState(null, '', res.url);
    dirty = false; wire();
    if (focus) { const h = $('#oops') || $('#focus'); if (h) { h.tabIndex = -1; h.focus({ preventScroll: true }); if (h.getBoundingClientRect().top < 0) h.scrollIntoView(); } }
  };
  const go = async (url, opt, focus) => {
    if (busy) return; busy = true;
    try { const r = await fetch(url, { credentials: 'same-origin', ...opt }); r.posted = !!opt; await show(r, focus); } catch { if (!opt) location.href = url; else throw 0; } finally { busy = false; }
  };
  const listen = () => {
    const v = $('[data-visit]'), id = v && v.dataset.visit;
    if (es && es.visit !== id) { es.close(); es = null; }
    if (!id || es) return;
    es = new EventSource('/r/' + id + '/live'); es.visit = id;
    const refresh = () => { if (!dirty) go('/r/' + id, undefined, false); };
    es.onopen = () => { if ($('[data-wait]')) refresh(); };
    es.addEventListener('change', e => { const d = JSON.parse(e.data), c = $('[data-visit]'); if (c && !(d.rev && d.rev <= +c.dataset.rev)) refresh(); });
  };
  const wire = () => {
    $$('form[data-swap]').forEach(f => { f.onsubmit = e => {
      e.preventDefault(); const b = e.submitter, d = new URLSearchParams(new FormData(f, b)); if (b) b.disabled = true;
      go(f.action, { method: 'POST', body: d }, true).catch(() => { if (b) b.disabled = false; });
    }; });
    $$('a[data-swap]').forEach(a => { a.onclick = e => { if (e.ctrlKey || e.metaKey || e.shiftKey) return; e.preventDefault(); go(a.href, undefined, true); }; });
    $$('.stage input, .stage textarea').forEach(i => i.addEventListener('input', () => { if (!i.dataset.tick) dirty = true; }));
    $$('[data-none]').forEach(n => { const all = $$('[name=a]', n.form); all.forEach(x => x.addEventListener('change', () => { if (x.checked) all.forEach(y => { if ((x === n) !== (y === n)) y.checked = false; }); })); });
    $$('[data-tick]').forEach(t => { t.onchange = () => fetch('/r/' + $('[data-visit]').dataset.visit + '/tick', { method: 'POST', body: new URLSearchParams({ line: t.dataset.tick, on: t.checked ? 1 : 0 }) }); });
    $$('[data-copy]').forEach(b => { b.onclick = async () => { const i = document.getElementById(b.dataset.copy); try { await navigator.clipboard.writeText(i.value); } catch { i.select(); document.execCommand('copy'); } b.textContent = b.dataset.done; }; });
    $$('[data-print]').forEach(b => { b.onclick = () => print(); });
    listen(); tell();
  };
  const tell = () => { if (parent !== window) parent.postMessage({ fingerpost: 1, height: Math.ceil($('#flow').getBoundingClientRect().height) }, '*'); };
  if (parent !== window) new ResizeObserver(tell).observe(document.body);
  addEventListener('pagehide', () => { if (es) es.close(); es = null; }); addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
  wire();
})();
