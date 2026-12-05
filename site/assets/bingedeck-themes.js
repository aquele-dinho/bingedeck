// BingeDeck — temas do baralho (docs/temas.md).
//
// Um tema é um conjunto de grupos de cartas (anões, elfos…) que limita o baralho de
// uma partida. Cada facção já é um grupo ("faction:<nome>"); grupos extras vêm de
// "groups" no deck.json e das "tags" das cartas. "related" diz quais grupos combinam;
// vale nos dois sentidos, e uma escolha só é válida se todos combinam dois a dois.
// As mesmas regras estão no servidor (server/internal/deck/groups.go): quem manda é
// o servidor, esta cópia só evita pedir o que ele vai recusar.
//
//   const th = BingeDeckThemes.create({ cards, groups });       // dados do deck.json
//   th.resolve(['faction:Elfos', 'faction:Anões'])              // { ok, cards, groups, specialDropped } ou { ok:false, error }
//   th.canAdd(selection, 'faction:Anões')                       // adicionar ainda combina?
//   th.render({ selection, prefix, label, visible, text, onToggle })   // HTML da lista de grupos
(function () {
  'use strict';

  const MIN_CARDS = 8;   // mínimo de cartas para jogar com tema
  const MAX_GROUPS = 8;
  const FACTION = 'faction:';

  function esc(s) {
    return String(s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  function create(deck) {
    const cards = deck.cards || [];
    const declared = Array.isArray(deck.groups) ? deck.groups : [];

    // Grupos na mesma ordem do servidor: facções (pela primeira carta) e depois os declarados.
    const ids = [];
    cards.forEach(c => { const id = FACTION + c.faction; if (!ids.includes(id)) ids.push(id); });
    declared.forEach(g => { if (!g.id.startsWith(FACTION) && !ids.includes(g.id)) ids.push(g.id); });

    const isMember = (card, id) =>
      (id.startsWith(FACTION) && card.faction === id.slice(FACTION.length)) || (card.tags || []).includes(id);
    const related = (a, b) => declared.some(g =>
      (g.id === a && (g.related || []).includes(b)) || (g.id === b && (g.related || []).includes(a)));
    const membersOf = id => cards.filter(c => isMember(c, id));

    // Super Trunfo: a regra continua valendo se a carta e alguma carta da letra que o vence estão no tema.
    const special = ((deck.rules && deck.rules.special) || []).find(r => r.type === 'super-trunfo') || null;
    const letterOf = c => { const m = /([A-Z])$/.exec(c.code || ''); return m ? m[1] : ''; };

    function resolve(selection) {
      const sel = [...new Set(selection || [])];
      if (!sel.length) return { ok: false, error: 'empty' };
      if (sel.length > MAX_GROUPS) return { ok: false, error: 'many' };
      if (sel.some(id => !ids.includes(id))) return { ok: false, error: 'unknown' };
      const groups = ids.filter(id => sel.includes(id));
      for (let i = 0; i < groups.length; i++)
        for (let j = i + 1; j < groups.length; j++)
          if (!related(groups[i], groups[j])) return { ok: false, error: 'unrelated' };
      const chosen = cards.filter(c => groups.some(id => isMember(c, id)));
      let specialDropped = false;
      if (special) {
        const has = chosen.some(c => c.id === special.card);
        const loser = chosen.some(c => c.id !== special.card && letterOf(c) === special.losesToLetter);
        specialDropped = !has || !loser;
      }
      return { ok: true, groups, cards: chosen, specialDropped, enough: chosen.length >= MIN_CARDS };
    }

    // Adicionar o grupo à escolha ainda combina com todos os já escolhidos?
    function canAdd(selection, id) {
      return (selection || []).every(s => s === id || related(s, id));
    }

    // Lista de grupos (checkboxes) pronta para pôr no HTML.
    //   selection: ids escolhidos · prefix: prefixo dos ids dos elementos · label(id): nome do grupo
    //   visible(card): a carta pode aparecer (spoilers); grupos sem carta visível não são mostrados
    //   text: { legend, hint, unrelated, count(n), enough } · onToggle: nome da função global (recebe o id do grupo)
    function render(o) {
      const vis = o.visible || (() => true);
      const sel = o.selection || [];
      const items = ids.map(id => {
        const shown = membersOf(id).filter(vis).length;
        if (!shown) return '';
        const on = sel.includes(id);
        const free = on || canAdd(sel, id);
        const dom = `${o.prefix}-${ids.indexOf(id)}`;
        return `<label class="theme-opt${free ? '' : ' off'}" for="${dom}"${free ? '' : ` title="${esc(o.text.unrelated)}"`}>
          <input type="checkbox" id="${dom}" ${on ? 'checked' : ''} ${free ? '' : 'disabled'}
            onchange="${o.onToggle}(${esc(JSON.stringify(id))}, '${dom}')">
          <span>${esc(o.label(id))}</span> <span class="theme-n">${esc(o.text.count(shown))}</span></label>`;
      }).join('');
      return `<fieldset class="theme-fieldset"><legend>${esc(o.text.legend)}</legend>${items}</fieldset>`;
    }

    return { ids, resolve, canAdd, membersOf, render, MIN_CARDS };
  }

  window.BingeDeckThemes = { create, MIN_CARDS, MAX_GROUPS };
})();
