package application

import (
	"context"
	"fmt"
	"github.com/neelalala/snake/internal/domain"
	"github.com/neelalala/snake/internal/infrastructure/ui/gui"
	"log"
	"net"
)

func (a *App) bindGUIEvents() {
	a.gui.SetOnNewGame(func() {
		log.Println("Starting new game as MASTER...")
		a.LeaveGame()

		ctx, cancel := context.WithCancel(context.Background())
		a.cancelGame = cancel

		a.role = domain.RoleMaster
		a.masterAddr = nil
		a.engine.StartNewGame("{placeholder}", a.config)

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

		go a.runGameLoop(ctx)
	})

	a.gui.SetOnJoinGame(func(gameKey string) {
		a.LeaveGame()
		a.gamesMutex.Lock()
		discGame, ok := a.knownGames[gameKey]
		a.gamesMutex.Unlock()

		if !ok {
			log.Printf("Game %s not found locally", gameKey)
			return
		}

		a.config = discGame.game.Config

		addr, err := net.ResolveUDPAddr("udp", gameKey)
		if err != nil {
			log.Printf("Invalid address: %v", err)
			return
		}

		log.Printf("Joining game %s (%s)...", discGame.game.Name, gameKey)

		msg := a.protoBuilder.NewJoinMsg(
			a.nextSeq(),
			a.myName,
			discGame.game.Name,
			domain.RoleNormal,
		)
		a.network.Send(msg, addr)
	})

	a.gui.SetOnChangeDir(func(d domain.Direction) {
		if a.role == domain.RoleMaster {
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
	})
}

func (a *App) LeaveGame() {
	if a.role == domain.RoleMaster {
		a.handleMasterExit()
	}

	a.role = domain.RoleNormal
	a.masterAddr = nil
	a.lastSteer = make(map[int32]int64)
	a.engine.Stop()

	a.myID = generateID()

	log.Println("Left previous game, state reset.")
}

func (a *App) updateGUIList() {
	a.gamesMutex.Lock()
	list := make([]gui.Game, 0, len(a.knownGames))
	for _, g := range a.knownGames {
		guiGame := gui.Game{
			Key:        g.ip.String(),
			MasterName: g.game.Name,
			Players:    len(g.game.Players),
			Size:       fmt.Sprintf("%dx%d", g.game.Config.Width, g.game.Config.Height),
			CanJoin:    g.game.CanJoin,
		}
		list = append(list, guiGame)
	}
	a.gamesMutex.Unlock()
	a.gui.UpdateGamesList(list)
}
