// BingeDeck — "voltar de onde parei" (docs/retomar.md).
//
// Guarda no aparelho (localStorage, nada vai para o servidor) onde a pessoa estava:
// qual guia, e o estado da tela de cada guia (visão, spoilers, filtros, rolagem…).
// Quem decide o que entra em cada guia é o próprio guia; aqui só o armazenamento,
// a validade e o "abrir o último guia" do app instalado.
//
//   const saved = BingeDeckResume.load('aneis-de-poder');   // objeto ou null (nunca lança)
//   BingeDeckResume.save('aneis-de-poder', { view: 'map' });
//   BingeDeckResume.launchTarget();                          // 'aneis-de-poder' ou null (página inicial)
(function () {
  'use strict';

  const KEY = 'bingedeck:last';
  const VERSION = 1;
  const STATE_MAX_AGE = 30 * 24 * 60 * 60 * 1000; // o que a pessoa escolheu num guia vale por 30 dias
  const LAUNCH_MAX_AGE = 12 * 60 * 60 * 1000;     // o app instalado reabre no último guia até 12 h depois
  const SLUG = /^[a-z0-9][a-z0-9-]{0,39}$/;

  const empty = () => ({ v: VERSION, guide: null, at: 0, guides: {} });

  function read() {
    try {
      const r = JSON.parse(localStorage.getItem(KEY) || 'null');
      if (r && r.v === VERSION && r.guides && typeof r.guides === 'object' && !Array.isArray(r.guides)) return r;
    } catch (e) { /* ausente, corrompido ou armazenamento bloqueado */ }
    return empty();
  }
  function write(r) {
    try { localStorage.setItem(KEY, JSON.stringify(r)); } catch (e) { /* sem armazenamento: segue sem lembrar */ }
  }

  const standalone = () =>
    (window.matchMedia && window.matchMedia('(display-mode: standalone)').matches) || navigator.standalone === true;

  window.BingeDeckResume = {
    // Estado salvo de um guia, ou null (não existe, expirou ou o guia é inválido).
    // O guia ainda valida cada campo: este objeto é só o que estava no armazenamento.
    load(guide) {
      if (!SLUG.test(guide)) return null;
      const g = read().guides[guide];
      if (!g || typeof g !== 'object' || typeof g.at !== 'number' || Date.now() - g.at > STATE_MAX_AGE) return null;
      return g.state && typeof g.state === 'object' ? g.state : null;
    },
    // Guarda o estado do guia e marca este como o último aberto.
    save(guide, state) {
      if (!SLUG.test(guide)) return;
      const r = read(), now = Date.now();
      r.guide = guide; r.at = now;
      r.guides[guide] = { at: now, state };
      write(r);
    },
    // Estava na página inicial: o próximo início do app abre nela, não no último guia.
    visitHome() {
      const r = read();
      r.guide = null; r.at = Date.now();
      write(r);
    },
    // Guia a abrir quando o app instalado é iniciado (start_url com ?source=pwa, sem fragmento).
    // Um link comum para a página inicial nunca redireciona: sempre dá para voltar a ela.
    launchTarget() {
      if (!standalone() || !/[?&]source=pwa(&|$)/.test(location.search) || location.hash) return null;
      const r = read();
      return r.guide && SLUG.test(r.guide) && Date.now() - r.at <= LAUNCH_MAX_AGE ? r.guide : null;
    },
    // "Esquecer onde parei": apaga o estado de todos os guias. A sala do jogo e o nome
    // continuam (têm as próprias chaves e a sala expira sozinha em 24 h).
    clear() { try { localStorage.removeItem(KEY); } catch (e) { /* nada a apagar */ } },
    get hasData() { return read().at > 0; },
  };
})();
