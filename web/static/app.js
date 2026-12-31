(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-toggle]').forEach(b => b.onclick = () => document.getElementById(b.dataset.toggle).classList.toggle('open'));
  $$('[data-submit]').forEach(s => s.onchange = () => s.form.submit());
  $$('[data-print]').forEach(b => b.onclick = () => print());
  const sent = new WeakMap();
  document.addEventListener('submit', e => {
    const b = e.submitter, f = e.target; if (b && b.dataset.confirm && !confirm(b.dataset.confirm)) return e.preventDefault();
    if (e.defaultPrevented || f.getAttribute('method') !== 'post') return;
    const what = [b?.getAttribute('formaction') || f.getAttribute('action'), ...[...new FormData(f)].map(([k, v]) => k + '=' + (v.name ?? v)), b?.name, b?.value].join('\n');
    if (sent.get(f) === what) return e.preventDefault(); // a double click sends the same form only once
    setTimeout(() => { if (!e.defaultPrevented) { sent.set(f, what); setTimeout(() => sent.delete(f), 10000); } });
  });
  const links = $$('aside nav a').filter(a => location.pathname === a.pathname || (!['/app', '/admin'].includes(a.pathname) && location.pathname.startsWith(a.pathname + '/')));
  if (links.length) links.at(-1).classList.add('on');
  if (document.body.classList.contains('app')) {
    const es = new EventSource('/app/live'); window.live = es;
    addEventListener('pagehide', () => es.close()); addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
    es.addEventListener('notification', e => {
      const d = JSON.parse(e.data), u = $('#unread'); u.hidden = false; u.textContent = +(u.textContent || 0) + 1;
      const t = document.createElement('a'); t.className = 'toast'; t.textContent = d.title; t.href = d.href || '/app/notifications'; document.body.append(t); setTimeout(() => t.remove(), 6000);
    });
  }
})();
(() => {
  const $$ = (s, r = document) => [...r.querySelectorAll(s)];
  const show = f => { const s = f.querySelector('[data-shows]'); if (s) $$('[data-for]', f).forEach(d => { d.hidden = !d.dataset.for.split(' ').includes(s.value); }); };
  $$('form[data-kind]').forEach(f => { const s = f.querySelector('[data-shows]'); if (s) s.addEventListener('change', () => show(f)); show(f); });
  $$('[data-more]').forEach(b => { b.onclick = () => { const all = $$('.lf', b.parentNode), n = all.at(-1).cloneNode(true); $$('textarea,input', n).forEach(x => { x.value = ''; }); $$('select', n).forEach(x => { x.selectedIndex = 0; }); all.at(-1).after(n); n.querySelector('textarea').focus(); }; });
  $$('[data-into]').forEach(i => { i.onchange = async () => { if (i.files[0]) document.getElementById(i.dataset.into).value = await i.files[0].text(); }; });
})();
