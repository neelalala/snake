package main

import (
	"flag"
	"fmt"
	"github.com/neelalala/snake/internal/application"
	"github.com/neelalala/snake/internal/domain"
	"github.com/neelalala/snake/internal/infrastructure"
	"github.com/neelalala/snake/internal/infrastructure/gui"
	"log"
)

// TODO pinging loop should stop when leaving game, that also will update ping interval when config been changed
// TODO been able to join as viewer
func main() {
	port := flag.Int("port", 8888, "UDP port to listen on")
	name := flag.String("name", "", "Name of the snake")
	flag.Parse()

	if *name == "" {
		*name = fmt.Sprintf("%s%d", "Snake", *port)
	}

	log.Printf("Starting Snake Client on port %d...", *port)

	cfg := domain.GameConfig{
		Width:        40,
		Height:       30,
		FoodStatic:   1,
		StateDelayMs: 100,
	}

	netManager, err := infrastructure.NewNetworkManager(*port, 100)
	if err != nil {
		log.Fatalf("Failed to start network: %v", err)
	}

	gameGUI := gui.NewGameWindow(*name, cfg)

	app := application.NewApp(*name, cfg, netManager, gameGUI)

	app.Run()
}
