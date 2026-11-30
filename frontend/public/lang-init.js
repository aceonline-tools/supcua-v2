(function () {
  var l = String(window.__lang || '').toLowerCase().split(/[-_]/)[0];
  if (l !== 'vi') return;
  var b = window.__i18nBoot || {};
  var T = { 'loader.starting': 'Đang khởi động…', 'loader.continue': 'Tiếp tục' };
  document.documentElement.lang = 'vi';
  function put(el, id) {
    if (el) el.textContent = typeof b[id] === 'string' && b[id] ? b[id] : T[id];
  }
  put(document.getElementById('boot-st'), 'loader.starting');
  put(document.getElementById('boot-go'), 'loader.continue');
})();
