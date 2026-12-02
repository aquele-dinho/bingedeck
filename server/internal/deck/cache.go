package deck

import (
	"context"
	"sync"
	"time"
)

// Cache guarda baralhos carregados por alguns minutos. Partidas novas pegam a
// versão publicada mais recente depois que o prazo expira; partidas em
// andamento continuam com o *Loaded que receberam (versão fixa).
type Cache struct {
	Source  Source
	Options Options
	TTL     time.Duration
	// Now permite controlar o relógio nos testes.
	Now func() time.Time
	// Observe, se definido, recebe CacheHit, CacheMiss ou CacheError (métricas).
	Observe func(event string)

	mu       sync.Mutex
	entries  map[string]cacheEntry
	inflight map[string]*call
}

// Eventos passados a Cache.Observe.
const (
	CacheHit   = "hit"   // cópia recente ou leitura já em andamento
	CacheMiss  = "miss"  // leitura da fonte
	CacheError = "error" // a leitura da fonte falhou
)

func (c *Cache) observe(event string) {
	if c.Observe != nil {
		c.Observe(event)
	}
}

type cacheEntry struct {
	loaded *Loaded
	at     time.Time
}

type call struct {
	done   chan struct{}
	loaded *Loaded
	err    error
}

func (c *Cache) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Get devolve o baralho do guia, carregando da fonte se não houver cópia
// recente. Chamadas simultâneas para o mesmo guia fazem uma única leitura.
func (c *Cache) Get(ctx context.Context, guideID string) (*Loaded, error) {
	c.mu.Lock()
	if c.entries == nil {
		c.entries = map[string]cacheEntry{}
		c.inflight = map[string]*call{}
	}
	if e, ok := c.entries[guideID]; ok && c.now().Sub(e.at) < c.TTL {
		c.mu.Unlock()
		c.observe(CacheHit)
		return e.loaded, nil
	}
	if cl, ok := c.inflight[guideID]; ok {
		c.mu.Unlock()
		c.observe(CacheHit)
		select {
		case <-cl.done:
			return cl.loaded, cl.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	cl := &call{done: make(chan struct{})}
	c.inflight[guideID] = cl
	c.mu.Unlock()
	c.observe(CacheMiss)

	// A leitura não usa o ctx de quem chamou: se essa pessoa desistir, as
	// outras que esperam pelo mesmo guia continuam sendo atendidas.
	loadCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	cl.loaded, cl.err = Load(loadCtx, c.Source, guideID, c.Options)
	cancel()
	if cl.err != nil {
		c.observe(CacheError)
	}

	c.mu.Lock()
	delete(c.inflight, guideID)
	if cl.err == nil {
		c.entries[guideID] = cacheEntry{loaded: cl.loaded, at: c.now()}
	}
	c.mu.Unlock()
	close(cl.done)

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
		return cl.loaded, cl.err
	}
}
