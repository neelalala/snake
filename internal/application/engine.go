package application

import (
	"github.com/neelalala/snake/internal/application/ui"
	"github.com/neelalala/snake/internal/domain"
	"time"
)

type GameEngine struct {
	field    *domain.Field
	ui       ui.Interface
	playerId uint32
	stop     chan struct{}
}

func NewGameEngine(field *domain.Field, ui ui.Interface, playerId uint32) *GameEngine {
	return &GameEngine{
		field:    field,
		ui:       ui,
		playerId: playerId,
		stop:     make(chan struct{}),
	}
}

func (g *GameEngine) Run() {
	go func() {
		if err := g.ui.Run(); err != nil {
			panic(err)
		}
	}()
	defer g.ui.Stop()

	ticker := time.NewTicker(time.Millisecond * time.Duration(g.field.Config.StateDelayMs))
	defer ticker.Stop()

	g.field.SpawnFood()

	for {
		select {
		case <-g.stop:
			return

		case ev, ok := <-g.ui.Events():
			if !ok {
				return
			}
			switch ev.Type {
			case ui.EventSteer:
				if snake, ok := g.field.Snakes[g.playerId]; ok {
					snake.Steer(ev.Dir)
				}
			case ui.EventNewGame:

			case ui.EventJoinGame:

			case ui.EventExit:

			}

		case <-ticker.C:
			g.field.MoveSnake(g.playerId)

			g.field.SpawnFood()

			g.ui.RenderGame(g.field, g.playerId)
		}
	}
}
