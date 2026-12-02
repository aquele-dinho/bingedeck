// BingeDeck — contagem de visitas sem cookies (Cloudflare Web Analytics).
//
// Privacidade (detalhes em /privacidade/ e docs/analytics.md):
//   - sem cookies, sem localStorage, sem identificador de visitante;
//   - só carrega nos endereços públicos listados abaixo (nunca em localhost);
//   - não carrega se o navegador pedir para não ser rastreado (GPC ou Do Not Track).
//
// Para ligar: crie o site no painel da Cloudflare (Web Analytics → Add a site →
// instalação pelo snippet JS) e cole o token do snippet abaixo. O token é público
// (vai no HTML de qualquer jeito), não é segredo. Token vazio = nada é carregado.
(function () {
  'use strict';

  const TOKENS = {
    'bingedeck.tiodati.dev': 'ae1899ba0aad4bb396b9437d44964824',
    'aquele-dinho.github.io': ''
  };

  const token = TOKENS[location.hostname];
  if (!token) return;
  if (navigator.globalPrivacyControl === true) return;
  if (navigator.doNotTrack === '1' || window.doNotTrack === '1') return;

  const s = document.createElement('script');
  s.defer = true;
  s.src = 'https://static.cloudflareinsights.com/beacon.min.js';
  s.setAttribute('data-cf-beacon', JSON.stringify({ token: token, spa: false }));
  document.head.appendChild(s);
})();
