package application

import (
	"context"
	"github.com/neelalala/snake/internal/domain"
	"github.com/neelalala/snake/internal/infrastructure/ui/gui"
	pb "github.com/neelalala/snake/pkg/proto"
	"log"
	"net"
	"time"
)

func (a *App) handlePing(msg *pb.GameMessage, addr *net.UDPAddr) {
	//log.Printf("Ping from %d", msg.GetSenderId())
}

func (a *App) handleSteer(msg *pb.GameMessage, addr *net.UDPAddr) {
	if a.role != domain.RoleMaster {
		return
	}
	senderID := msg.GetSenderId()
	seq := msg.GetMsgSeq()
	dir := a.protoMapper.ToDomainDirection(msg.GetSteer().GetDirection())

	if seq <= a.lastSteer[senderID] {
		return
	}
	a.engine.Steer(senderID, dir)
}

func (a *App) handleAck(msg *pb.GameMessage, addr *net.UDPAddr) {
	a.network.ProcessAck(msg.GetMsgSeq(), addr)

	recId := msg.GetReceiverId()
	if recId != 0 {
		if a.myID != recId {
			a.myID = recId
		}

		a.masterAddr = addr

		if a.role == domain.RoleViewer {
			a.role = domain.RoleNormal
		}
	}
}

func (a *App) handleState(msg *pb.GameMessage, addr *net.UDPAddr) {
	cfg := a.config
	myID := a.myID
	gameState := a.protoMapper.ToDomainGame(msg.GetState().GetState(), cfg)

	ok := a.engine.SetGameState(gameState)
	if !ok {
		return
	}

	renderState := gui.DomainToGUIState(
		gameState.Config,
		gameState.Snakes,
		gameState.Foods,
		gameState.Players,
		myID,
	)
	a.gui.UpdateGameState(renderState)
}

func (a *App) handleAnnouncement(msg *pb.GameMessage, addr *net.UDPAddr) {
	domainGames := a.protoMapper.ToDomainGames(msg.GetAnnouncement())
	if len(domainGames) == 0 {
		return
	}

	game := domainGames[0]
	key := addr.String()
	log.Printf("Received Announcement Message: %dx%d, time=%d", game.Config.Width, game.Config.Height, game.Config.StateDelayMs)

	a.gamesMutex.Lock()

	a.knownGames[key] = discoveredGame{
		lastSeen: time.Now(),
		game:     &game,
		ip:       addr,
	}

	a.gamesMutex.Unlock()

	a.updateGUIList()
}

func (a *App) handleDiscoverMsg(msg *pb.GameMessage, addr *net.UDPAddr) {
	if a.role == domain.RoleMaster {
		a.sendAnnouncement(addr)
	}
}

func (a *App) handleJoin(msg *pb.GameMessage, addr *net.UDPAddr) {
	log.Printf("Received JOIN from %s", addr)
	if a.role == domain.RoleMaster {

		var existingPlayerID int32 = 0
		players := a.engine.GetPlayers()
		for id, p := range players {
			if p.Addr != nil && p.Addr.String() == addr.String() {
				existingPlayerID = id
				break
			}
		}

		if existingPlayerID != 0 {
			p := players[existingPlayerID]

			if p.Role == domain.RoleViewer {
				log.Printf("Viewer %d respawning...", existingPlayerID)

				p.Role = domain.RoleNormal
				p.Score = 0
				p.Name = msg.GetJoin().GetPlayerName()

				a.engine.SpawnSnake(existingPlayerID)

				ack := a.protoBuilder.NewAckMsg(msg.GetMsgSeq(), a.myID, existingPlayerID)
				a.network.Send(ack, addr)
				return
			} else {
				ack := a.protoBuilder.NewAckMsg(msg.GetMsgSeq(), a.myID, existingPlayerID)
				a.network.Send(ack, addr)
				return
			}
		}
		newPlayerID := generateID()

		newPlayer := &domain.Player{
			ID:    newPlayerID,
			Name:  msg.GetJoin().GetPlayerName(),
			Role:  domain.RoleNormal,
			Type:  domain.TypeHuman,
			Score: 0,
			Addr:  addr,
		}

		a.engine.AddOrUpdatePlayer(newPlayer)
		a.engine.SpawnSnake(newPlayerID)

		log.Printf("Added new player: %s (ID: %d)", newPlayer.Name, newPlayer.ID)

		a.assignDeputy()

		ack := a.protoBuilder.NewAckMsg(msg.GetMsgSeq(), a.myID, newPlayerID)
		a.network.Send(ack, addr)
	}
}

func (a *App) handleErrorMsg(msg *pb.GameMessage, addr *net.UDPAddr) {
	log.Printf("Received Error: %s", msg.GetError().GetErrorMessage())
}

func (a *App) handleRoleChangeMsg(msg *pb.GameMessage, addr *net.UDPAddr) {
	senderRole := msg.GetRoleChange().GetSenderRole()
	receiverRole := msg.GetRoleChange().GetReceiverRole()

	senderID := msg.GetSenderId()

	if senderRole == pb.NodeRole_MASTER {
		a.masterAddr = addr
		players := a.engine.GetPlayers()
		if p, ok := players[senderID]; ok {
			p.Role = domain.RoleMaster
			a.engine.AddOrUpdatePlayer(p)
		}
	}

	if receiverRole == pb.NodeRole_MASTER {
		log.Println("I am a master now")

		a.role = domain.RoleMaster
		a.masterAddr = nil
		a.deputyID = 0

		a.engine.RemovePlayer(senderID)

		ctx, cancel := context.WithCancel(context.Background())
		a.cancelGame = cancel
		go a.runGameLoop(ctx)

		a.assignDeputy()
		return
	}

	if receiverRole == pb.NodeRole_DEPUTY {
		log.Println("I am a deputy now")
		a.role = domain.RoleDeputy
		return
	}

	if receiverRole == pb.NodeRole_VIEWER {
		log.Println("I died, mow I am a viewer now")
		a.role = domain.RoleViewer
		return
	}

	if senderRole == pb.NodeRole_VIEWER {
		if a.role == domain.RoleMaster {
			log.Printf("Player %d left the game.", senderID)
			a.engine.RemovePlayer(senderID)
			if senderID == a.deputyID {
				a.assignDeputy()
			}
		}
		return
	}
}
