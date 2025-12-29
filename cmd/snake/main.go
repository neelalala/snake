package main

import (
	"flag"
	"github.com/neelalala/snake/internal/application"
	"github.com/neelalala/snake/internal/domain"
	"github.com/neelalala/snake/internal/infrastructure"
	"github.com/neelalala/snake/internal/infrastructure/ui/gui"
	"log"
)

func main() {
	port := flag.Int("port", 8080, "UDP port to listen on")
	flag.Parse()

	log.Printf("Starting Snake Client on port %d...", *port)

	cfg := domain.GameConfig{
		Width:        40,
		Height:       30,
		FoodStatic:   1,
		StateDelayMs: 100,
	}

	netManager, err := infrastructure.NewNetworkManager(*port)
	if err != nil {
		log.Fatalf("Failed to start network: %v", err)
	}

	gameGUI := gui.NewGameWindow()

	app := application.NewApp(cfg, netManager, gameGUI)

	app.Run()
}
