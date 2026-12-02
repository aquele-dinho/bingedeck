// BingeDeck — app instalável (PWA). Detalhes e estratégia de cache: docs/pwa.md.
//
//   - registra o service worker (sw.js, na raiz do site: o escopo cobre todos os guias);
//   - guarda o convite de instalação do navegador (Android/desktop) para a página inicial
//     mostrar o botão "Instalar o app";
//   - expõe window.BingeDeckPWA para a interface (a página inicial usa).
(function () {
  'use strict';

  // Endereço do sw.js relativo a este arquivo: funciona na raiz e em /bingedeck/.
  const script = document.currentScript;
  const swUrl = script ? new URL('../sw.js', script.src).href : null;

  const standalone = () =>
    (window.matchMedia && window.matchMedia('(display-mode: standalone)').matches) || navigator.standalone === true;
  // iPhone/iPad (inclusive iPadOS, que se apresenta como Mac com tela de toque) no Safari.
  const ua = navigator.userAgent;
  const iosDevice = /iPhone|iPad|iPod/.test(ua) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
  const iosSafari = iosDevice && /Safari/.test(ua) && !/CriOS|FxiOS|EdgiOS|OPiOS/.test(ua);

  let deferred = null;
  const listeners = new Set();
  const api = window.BingeDeckPWA = {
    get installed() { return standalone(); },
    get canPrompt() { return !!deferred; },
    // iOS não tem convite: o jeito é Compartilhar → Adicionar à Tela de Início.
    get needsIosHint() { return iosSafari && !standalone(); },
    onChange(fn) { listeners.add(fn); },
    async install() {
      if (!deferred) return 'unavailable';
      const ev = deferred;
      deferred = null;
      ev.prompt();
      const choice = await ev.userChoice.catch(() => ({ outcome: 'dismissed' }));
      notify();
      return choice.outcome;
    },
  };
  const notify = () => listeners.forEach(fn => { try { fn(); } catch (e) { /* ignora */ } });

  window.addEventListener('beforeinstallprompt', ev => { ev.preventDefault(); deferred = ev; notify(); });
  window.addEventListener('appinstalled', () => { deferred = null; notify(); });
  if (window.matchMedia) {
    const mq = window.matchMedia('(display-mode: standalone)');
    (mq.addEventListener ? mq.addEventListener.bind(mq, 'change') : mq.addListener.bind(mq))(notify);
  }

  if (swUrl && 'serviceWorker' in navigator && (location.protocol === 'https:' || location.hostname === 'localhost' || location.hostname === '127.0.0.1')) {
    window.addEventListener('load', () => {
      navigator.serviceWorker.register(swUrl).catch(e => console.warn('service worker:', e));
    });
  }
})();
