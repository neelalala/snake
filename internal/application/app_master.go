package application

import (
	"context"
	"github.com/neelalala/snake/internal/domain"
	"github.com/neelalala/snake/internal/infrastructure/ui/gui"
	pb "github.com/neelalala/snake/pkg/proto"
	"log"
	"time"
)

func (a *App) runGameLoop(ctx context.Context) {
	log.Println("--- GAME LOOP STARTED ---")

	delay := time.Duration(a.config.StateDelayMs) * time.Millisecond
	if delay == 0 {
		delay = 100 * time.Millisecond
	}

	ticker := time.NewTicker(delay)
	defer ticker.Stop()

	nodeTimeout := delay * 3

	for {
		select {
		case <-ctx.Done():
			log.Println("GAME LOOP STOPPED")
			return

		case <-ticker.C:
			if a.role != domain.RoleMaster {
				return
			}

			a.removeInactivePlayers(nodeTimeout)

			deadPlayers := a.engine.Update()

			snapshot := a.engine.GetStateSnapshot()
			stateMsg := a.protoBuilder.NewStateMsg(a.nextSeq(), a.myID, *snapshot)

			renderState := gui.DomainToGUIState(
				a.config,
				snapshot.Snakes,
				snapshot.Foods,
				snapshot.Players,
				a.myID,
			)
			a.gui.UpdateGameState(renderState)

			for _, deadID := range deadPlayers {
				a.handlePlayerDeath(deadID)
			}

			a.broadcastState(stateMsg)
		}
	}
}

func (a *App) handlePlayerDeath(deadID int32) {
	player, exists := a.engine.GetPlayer(deadID)
	if !exists {
		return
	}

	log.Printf("Player %d died, becoming VIEWER", deadID)

	player.Role = domain.RoleViewer
	player.Score = 0
	a.engine.AddOrUpdatePlayer(player)

	if deadID == a.deputyID {
		log.Printf("Deputy %d died. Resetting deputy.", deadID)
		a.deputyID = 0
	}

	if deadID != a.myID {
		msg := a.protoBuilder.NewRoleChangeMsg(a.nextSeq(), a.myID, player.ID, domain.RoleMaster, domain.RoleViewer)
		a.network.Send(msg, player.Addr)
	} else {
		// TODO Not sure what to do when master dies...

		//msg := a.protoBuilder.NewRoleChangeMsg(a.nextSeq(), a.myID, a.deputyID, domain.RoleViewer, domain.RoleMaster)
		//deputy, ok := a.engine.GetPlayer(a.deputyID)
		//if !ok {
		//	log.Printf("Deputy assignet in master, but not present in game.Players")
		//	return
		//}
		//a.network.Send(msg, deputy.Addr)
	}

	if a.deputyID == 0 {
		a.assignDeputy()
	}
}

func (a *App) assignDeputy() {
	if p, ok := a.engine.GetPlayer(a.deputyID); ok && p.Role == domain.RoleDeputy {
		return
	}

	a.deputyID = 0

	players := a.engine.GetPlayers()

	for id, p := range players {
		if id != a.myID && p.Role == domain.RoleNormal {
			a.deputyID = id
			p.Role = domain.RoleDeputy
			a.engine.AddOrUpdatePlayer(p)
			msg := a.protoBuilder.NewRoleChangeMsg(a.nextSeq(), a.myID, a.deputyID, domain.RoleMaster, domain.RoleDeputy)
			a.network.Send(msg, p.Addr)

			log.Printf("Assigned new Deputy: %d (%s)", id, p.Name)
			return
		}
	}
	log.Println("No suitable candidate for Deputy found.")
}

func (a *App) handleMasterExit() {
	if a.deputyID != 0 {
		deputy, ok := a.engine.GetPlayer(a.deputyID)
		if ok && deputy.Addr != nil {
			log.Printf("Transferring Master role to Deputy %d (%s)", deputy.ID, deputy.Name)

			msg := a.protoBuilder.NewRoleChangeMsg(
				a.nextSeq(),
				a.myID,
				a.deputyID,
				domain.RoleMaster, // TODO RoleViewer?
				domain.RoleMaster,
			)

			_ = a.network.Send(msg, deputy.Addr)
		}
	}

	if a.cancelGame != nil {
		a.cancelGame()
		a.cancelGame = nil
	}
}

func (a *App) removeInactivePlayers(timeout time.Duration) {
	now := time.Now()
	players := a.engine.GetPlayers()
	count := 0 // number of players except master
	for id, p := range players {
		if id == a.myID {
			continue
		}

		lastSeen := a.network.LastReceivedFrom(p.Addr)
		if now.Sub(lastSeen) > timeout {
			log.Printf("Player %d (%s) timed out. Removing.", id, p.Name)

			a.engine.RemovePlayer(id)

			if id == a.deputyID {
				a.deputyID = 0
			}
		} else {
			count++
		}
	}

	if a.deputyID == 0 && count > 0 {
		a.assignDeputy()
	}
}

func (a *App) broadcastState(msg *pb.GameMessage) {
	players := a.engine.GetPlayers()
	for pID, p := range players {
		if pID == a.myID {
			continue
		}
		if p.Addr != nil {
			_ = a.network.Send(msg, p.Addr)
		}
	}
}

func (a *App) becomeMaster() {
	if a.role == domain.RoleMaster {
		return
	}

	log.Println("--- PROMOTING SELF TO MASTER ---")

	a.role = domain.RoleMaster
	oldMasterAddr := ""
	if a.masterAddr != nil {
		oldMasterAddr = a.masterAddr.String()
		a.masterAddr = nil
	}

	var oldMasterID int32 = 0
	players := a.engine.GetPlayers()

	for id, p := range players {
		if p.Addr != nil && p.Addr.String() == oldMasterAddr {
			oldMasterID = id
			p.Addr = nil
		}
	}

	if oldMasterID != 0 {
		log.Printf("Marking old master (ID: %d) as ZOMBIE", oldMasterID)
		a.engine.RemovePlayer(oldMasterID)
	}

	a.assignDeputy()

	ctx, cancel := context.WithCancel(context.Background())
	a.cancelGame = cancel

	go a.runGameLoop(ctx)

	for id, p := range players {
		if id == a.myID {
			continue
		}
		if p.Addr == nil {
			continue
		}

		receiverRole := p.Role

		if id == a.deputyID {
			receiverRole = domain.RoleDeputy
		}

		pbMsg := a.protoBuilder.NewRoleChangeMsg(
			a.nextSeq(),
			a.myID,
			id,
			domain.RoleMaster,
			receiverRole,
		)

		a.network.Send(pbMsg, p.Addr)
	}
}
