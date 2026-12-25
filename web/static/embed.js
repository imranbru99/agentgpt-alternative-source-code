// <script src="https://your-server/embed.js" data-page="plan-my-kitchen" async></script>
(() => {
  const me = document.currentScript; if (!me || !me.dataset.page) return;
  const home = new URL(me.src).origin, page = encodeURIComponent(me.dataset.page), lang = me.dataset.lang ? '&lang=' + encodeURIComponent(me.dataset.lang) : '';
  const f = document.createElement('iframe'); let heard = false;
  f.src = home + '/g/' + page + '?embed=1' + lang; f.title = me.dataset.title || 'Goal page'; f.loading = me.dataset.loading || 'eager'; f.allow = 'clipboard-write';
  f.style.cssText = 'display:block;width:100%;height:' + (parseInt(me.dataset.height, 10) || 620) + 'px;border:0';
  addEventListener('message', e => {
    if (e.source !== f.contentWindow || e.origin !== home || !e.data || e.data.fingerpost !== 1) return;
    heard = true; const h = Number(e.data.height); if (h > 0) f.style.height = Math.min(Math.max(h, 200), 20000) + 'px';
  });
  f.addEventListener('load', () => setTimeout(() => { // a website that is not on the list gets a link instead of an empty frame
    if (heard) return; const a = document.createElement('a'); a.href = home + '/g/' + page; a.textContent = f.title; a.target = '_blank'; a.rel = 'noopener'; f.replaceWith(a);
  }, 4000));
  me.after(f);
})();
