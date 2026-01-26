package application

import (
	"context"
	"fmt"
	"github.com/neelalala/snake/internal/domain"
	"github.com/neelalala/snake/internal/infrastructure/gui"
	"log"
	"net"
)

func (a *App) bindGUIEvents() {
	a.gui.SetOnNewGame(func(config domain.GameConfig, playerName, gameName string) {
		a.LeaveGame()
		log.Println("Starting new game")

		a.currentConfig = config

		a.myName = playerName
		a.myConfig = a.currentConfig
		a.myGameName = gameName
		a.myRole = domain.RoleMaster
		a.masterAddr = nil

		ctx, cancel := context.WithCancel(context.Background())
		a.cancelGame = cancel

		a.engine.StartNewGame(a.myGameName, a.currentConfig)

		me := &domain.Player{
			Name: a.myName,
			ID:   a.myID,
			Role: domain.RoleMaster,
			Type: domain.TypeHuman,
		}

		a.engine.AddOrUpdatePlayer(me)
		a.lastSteer = make(map[int32]int64)

		a.engine.SpawnSnake(a.myID)

		a.engine.SpawnFood()

		a.gamesMutex.Lock()
		a.knownGames = make(map[string]discoveredGame)
		a.gui.UpdateGamesList(nil)
		a.gamesMutex.Unlock()

		a.gui.ShowGameView()

		go a.runGameLoop(ctx)
	})

	a.gui.SetOnJoinGame(func(gameKey, myName string) {
		a.LeaveGame()
		a.gamesMutex.Lock()
		discGame, ok := a.knownGames[gameKey]
		a.gamesMutex.Unlock()

		a.myName = myName

		if !ok {
			log.Printf("Game %s not found locally", gameKey)
			return
		}

		a.currentConfig = discGame.game.Config

		addr, err := net.ResolveUDPAddr("udp", gameKey)
		if err != nil {
			log.Printf("Invalid address: %v", err)
			return
		}

		log.Printf("Joining game %s (%s)", discGame.game.Name, gameKey)

		msg := a.protoBuilder.NewJoinMsg(
			a.nextSeq(),
			a.myName,
			discGame.game.Name,
			domain.RoleNormal,
		)
		a.network.Send(msg, addr)

		a.gui.ShowGameView()
	})

	a.gui.SetOnChangeDir(func(d domain.Direction) {
		if a.myRole == domain.RoleMaster {
			a.engine.Steer(a.myID, d)
			return
		}

		if a.masterAddr != nil {
			msg := a.protoBuilder.NewSteerMsg(a.nextSeq(), a.myID, d)
			_ = a.network.Send(msg, a.masterAddr)
		}
	})

	a.gui.SetOnExit(func() {
		a.LeaveGame()
		a.gui.ShowMenuView()
	})
}

func (a *App) LeaveGame() {
	if a.myRole == domain.RoleMaster {
		a.handleMasterExit()
	} else {
		msg := a.protoBuilder.NewRoleChangeMsg(
			a.nextSeq(),
			a.myID,
			a.deputyID,
			domain.RoleViewer,
			domain.RoleMaster,
		)

		a.network.Send(msg, a.masterAddr)
	}

	a.myRole = domain.RoleNormal
	a.masterAddr = nil
	a.lastSteer = make(map[int32]int64)
	a.engine.Stop()

	a.myID = generateID()

	log.Println("Left previous game")
}

func (a *App) updateGUIList() {
	a.gamesMutex.Lock()
	list := make([]gui.Game, 0, len(a.knownGames))
	for _, g := range a.knownGames {
		guiGame := gui.Game{
			Key:     g.ip.String(),
			Name:    g.game.Name,
			Players: len(g.game.Players),
			Size:    fmt.Sprintf("%dx%d", g.game.Config.Width, g.game.Config.Height),
			CanJoin: g.game.CanJoin,
		}
		list = append(list, guiGame)
	}
	a.gamesMutex.Unlock()
	a.gui.UpdateGamesList(list)
}
