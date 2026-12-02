package room

import "time"

// Observer recebe eventos agregados das salas, para métricas. Os métodos são
// chamados no laço da sala e não podem bloquear. Nada que identifique
// jogadores passa por aqui: só guia, versão, contagens e durações.
type Observer interface {
	RoomCreated(guide, deckVersion string, players int)
	// RoomClosed informa a fase em que a sala foi fechada (lobby, playing, over).
	RoomClosed(guide, phase string)
	GameStarted(guide, deckVersion string, rematch bool)
	// GameEnded informa o motivo (EndFinished, EndForfeit ou EndAbandoned).
	GameEnded(guide, reason string, rounds int, d time.Duration)
	// AutoPick informa uma jogada automática por prazo esgotado.
	AutoPick(guide string)
}

type nopObserver struct{}

func (nopObserver) RoomCreated(string, string, int)              {}
func (nopObserver) RoomClosed(string, string)                    {}
func (nopObserver) GameStarted(string, string, bool)             {}
func (nopObserver) GameEnded(string, string, int, time.Duration) {}
func (nopObserver) AutoPick(string)                              {}
