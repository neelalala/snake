package ui

import "github.com/neelalala/snake/internal/domain"

type EventType int

const (
	EventSteer EventType = iota
	EventNewGame
	EventJoinGame
	EventExit
)

type Event struct {
	Type EventType

	Dir         domain.Direction
	NewGame     string
	JoinGameCfg domain.GameConfig
}
