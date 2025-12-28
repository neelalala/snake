package main

import (
	"github.com/neelalala/snake/internal/application"
	"github.com/neelalala/snake/internal/domain"
	infra "github.com/neelalala/snake/internal/infrastructure/ui"
)

func main() {
	cfg := domain.GameConfig{
		Width:        40,
		Height:       20,
		FoodStatic:   40 * 20,
		StateDelayMs: 15,
	}

	field := domain.NewField(cfg)

	myID := uint32(1)
	startSnake := domain.NewSnake(myID, domain.Coord{X: 10, Y: 10}, domain.RIGHT)

	field.Snakes[myID] = startSnake

	ui := infra.NewConsoleUI()

	engine := application.NewGameEngine(field, ui, myID)

	engine.Run()
}
