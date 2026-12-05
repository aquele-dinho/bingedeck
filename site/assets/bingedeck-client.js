// BingeDeck — cliente do jogo online (protocolo v1, docs/protocolo.md).
//
// Genérico: serve para qualquer guia. Cuida da conexão, do retorno automático
// quando a conexão cai e de lembrar a sessão (token) para voltar à sala depois
// de recarregar a página. A interface fica em cada guia.
//
//   const client = new BingeDeckClient({ serverUrl, guide, on: { joined, state, error, status } });
//   client.create('Ana', 2);  client.join(room, secret, 'Bia');  client.choose('poder');
//   client.create('Ana', 2, ['faction:Anões', 'faction:Elfos']);  // sala só com as cartas desses grupos
(function () {
  'use strict';

  const PROTOCOL = 1;
  const STORE_KEY = 'bingedeck:sessions';
  const SESSION_MAX_AGE = 24 * 60 * 60 * 1000;
  // Erros que encerram a sessão: não adianta tentar reconectar.
  const FATAL = new Set(['not_found', 'unauthorized', 'full', 'room_closed', 'unsupported_version', 'deck_unavailable', 'server_full', 'bad_request']);

  function loadSessions() {
    try {
      const all = JSON.parse(localStorage.getItem(STORE_KEY) || '{}');
      const now = Date.now();
      for (const k of Object.keys(all)) if (!all[k] || now - all[k].at > SESSION_MAX_AGE) delete all[k];
      return all;
    } catch (e) { return {}; }
  }
  function saveSessions(all) {
    try { localStorage.setItem(STORE_KEY, JSON.stringify(all)); } catch (e) { /* armazenamento indisponível */ }
  }

  // Endereço do servidor: ?server=wss://… (testes) → localhost em desenvolvimento → site/game.json.
  async function resolveServerUrl(gameConfigUrl) {
    const param = new URLSearchParams(location.search).get('server');
    if (param && /^wss?:\/\/[^\s]+$/.test(param)) return param;
    if (['localhost', '127.0.0.1', '[::1]'].includes(location.hostname)) return 'ws://localhost:8080/v1/ws';
    const res = await fetch(gameConfigUrl, { cache: 'no-cache' });
    if (!res.ok) throw new Error('game.json: HTTP ' + res.status);
    const cfg = await res.json();
    if (cfg.format !== 'bingedeck-game/v1' || !/^wss:\/\//.test(cfg.server || '')) throw new Error('game.json inválido');
    return cfg.server;
  }

  class BingeDeckClient {
    constructor({ serverUrl, guide, on = {} }) {
      this.serverUrl = serverUrl;
      this.guide = guide;
      this.on = on;
      this.ws = null;
      this.session = null; // { room, secret, token, seat }
      this.state = null;
      this.status = 'idle'; // idle | connecting | open | reconnecting | closed
      this.retry = 0;
      this.retryTimer = null;
      this.pendingHello = null;
      this.stopped = false;
    }

    // Sessão salva para uma sala (para voltar depois de recarregar).
    static savedSession(room) { return loadSessions()[room] || null; }
    static lastSession() {
      const all = Object.values(loadSessions());
      return all.sort((a, b) => b.at - a.at)[0] || null;
    }
    static forget(room) { const all = loadSessions(); delete all[room]; saveSessions(all); }
    static sessionByCode(code) { return Object.values(loadSessions()).find(s => s.code === code) || null; }

    // Endereço http(s) do servidor (link curto e QR code), a partir do ws(s)://…/v1/ws.
    static httpBase(serverUrl) { return serverUrl.replace(/^ws/, 'http').replace(/\/v1\/ws$/, '/'); }
    // Código no formato de exibição: K7P3-XQ9M.
    static prettyCode(code) { return code && code.length === 8 ? `${code.slice(0, 4)}-${code.slice(4)}` : code || ''; }

    _emit(name, arg) { try { this.on[name] && this.on[name](arg); } catch (e) { console.error(e); } }
    _setStatus(s) { this.status = s; this._emit('status', s); }

    // groups (opcional): ids de grupo de cartas; o servidor joga só com essas cartas (docs/temas.md).
    create(name, players, groups) {
      const msg = { t: 'create', v: PROTOCOL, guide: this.guide, players, name };
      if (Array.isArray(groups) && groups.length) msg.filter = { groups };
      this._start(msg);
    }
    join(room, secret, name) { this._start({ t: 'join', v: PROTOCOL, room, secret, name }); }
    joinByCode(code, name) { this._start({ t: 'join', v: PROTOCOL, code, name }); }
    resume(session) { this.session = session; this._start({ t: 'resume', v: PROTOCOL, room: session.room, token: session.token }); }

    choose(attr) { this._send({ t: 'choose', attr }); }
    rematch() { this._send({ t: 'rematch' }); }
    leave() {
      this._send({ t: 'leave' });
      if (this.session) BingeDeckClient.forget(this.session.room);
      this.close();
    }
    close() {
      this.stopped = true;
      clearTimeout(this.retryTimer);
      if (this.ws) { try { this.ws.close(1000); } catch (e) { /* já fechado */ } }
      this.ws = null;
      this._setStatus('closed');
    }

    _send(msg) {
      if (this.ws && this.ws.readyState === WebSocket.OPEN) this.ws.send(JSON.stringify(msg));
    }

    _start(hello) {
      this.stopped = false;
      this.pendingHello = hello;
      this.retry = 0;
      this._connect();
    }

    _connect() {
      clearTimeout(this.retryTimer);
      this._setStatus(this.retry ? 'reconnecting' : 'connecting');
      let ws;
      try { ws = new WebSocket(this.serverUrl); } catch (e) { this._scheduleRetry(); return; }
      this.ws = ws;
      ws.onopen = () => {
        // Depois da primeira entrada, reconexões usam o token.
        const hello = this.session && this.session.token
          ? { t: 'resume', v: PROTOCOL, room: this.session.room, token: this.session.token }
          : this.pendingHello;
        ws.send(JSON.stringify(hello));
      };
      ws.onmessage = ev => {
        let m;
        try { m = JSON.parse(ev.data); } catch (e) { return; }
        if (m.t === 'joined') {
          this.retry = 0;
          this.session = {
            room: m.room, seat: m.seat, token: m.token, guide: m.guide, code: m.code,
            secret: m.secret || (this.session && this.session.secret) || '', at: Date.now()
          };
          const all = loadSessions(); all[m.room] = this.session; saveSessions(all);
          this._setStatus('open');
          this._emit('joined', m);
        } else if (m.t === 'state') {
          this.state = m;
          this._emit('state', m);
        } else if (m.t === 'error') {
          if (FATAL.has(m.code)) {
            if (this.session) BingeDeckClient.forget(this.session.room);
            this.session = null;
            this.stopped = true;
          }
          this._emit('error', m);
        }
      };
      ws.onclose = () => {
        if (this.ws !== ws) return;
        this.ws = null;
        if (this.stopped) { this._setStatus('closed'); return; }
        this._scheduleRetry();
      };
      ws.onerror = () => { /* onclose cuida */ };
    }

    _scheduleRetry() {
      if (this.stopped) return;
      // Sem sessão ainda (falhou ao criar/entrar): desiste depois de algumas tentativas.
      if (!this.session && this.retry >= 3) {
        this._setStatus('closed');
        this._emit('error', { t: 'error', code: 'connect' });
        return;
      }
      const delay = Math.min(15000, 1000 * 2 ** this.retry) + Math.random() * 500;
      this.retry++;
      this._setStatus('reconnecting');
      this.retryTimer = setTimeout(() => this._connect(), delay);
    }
  }

  window.BingeDeckClient = BingeDeckClient;
  window.BingeDeckClient.resolveServerUrl = resolveServerUrl;
})();
