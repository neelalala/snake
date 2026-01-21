package application

import (
	"context"
	"fmt"
	"github.com/neelalala/snake/internal/domain"
	"github.com/neelalala/snake/internal/infrastructure"
	"github.com/neelalala/snake/internal/infrastructure/ui/gui"
	pb "github.com/neelalala/snake/pkg/proto"
	"log"
	"net"
	"sync"
	"time"
)

var discoveredGameExpirationTime = 3 * time.Second

type discoveredGame struct {
	game     *domain.Game
	lastSeen time.Time
	ip       *net.UDPAddr
}

type App struct {
	config       domain.GameConfig
	network      *infrastructure.NetworkManager
	gui          *gui.GameWindow
	protoBuilder *infrastructure.ProtoBuilder
	protoMapper  *infrastructure.ProtoMapper

	seq        int64
	myID       int32
	myName     string
	role       domain.NodeRole // TODO my role is already in engine.players[myID].Role, mb should delete this field
	masterAddr *net.UDPAddr

	engine *Engine

	gamesMutex sync.Mutex
	knownGames map[string]discoveredGame

	// Only for master
	lastSteer  map[int32]int64 // player id -> msg seq
	cancelGame context.CancelFunc
	deputyID   int32
}

func NewApp(name string, cfg domain.GameConfig, net *infrastructure.NetworkManager, ui *gui.GameWindow) *App {
	return &App{
		config:       cfg,
		network:      net,
		gui:          ui,
		protoBuilder: infrastructure.NewProtoBuilder(),
		protoMapper:  infrastructure.NewProtoMapper(),
		myID:         generateID(),
		myName:       name,
		role:         domain.RoleNormal,
		engine:       NewEngine(),
		knownGames:   make(map[string]discoveredGame),
		lastSteer:    make(map[int32]int64),
	}
}

func (a *App) Run() {
	a.network.Start()
	a.bindGUIEvents()

	go a.discoveryLoop()
	go a.messageLoop()
	go a.pingLoop()

	a.gui.Run()
}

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

func (a *App) discoveryLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		if a.role == domain.RoleMaster {
			a.sendAnnouncementMulticast()
		}
		msg := a.protoBuilder.NewDiscoveryMsg(a.nextSeq(), a.myID)
		a.network.SendMulticast(msg)

		a.cleanupOldGames()
	}
}

func (a *App) messageLoop() {
	for msg := range a.network.IncomingMessages() {
		if msg.Payload.GetSenderId() == a.myID {
			continue
		}

		recID := msg.Payload.GetReceiverId()
		if recID != 0 && recID != a.myID {
			_, isAck := msg.Payload.Type.(*pb.GameMessage_Ack)
			if !isAck {
				continue
			}
		}

		needsAck := a.network.RequiresAck(msg.Payload)
		if needsAck {
			ack := a.protoBuilder.NewAckMsg(msg.Payload.GetMsgSeq(), a.myID, msg.Payload.GetSenderId())
			a.network.Send(ack, msg.Addr)
		}

		switch msg.Payload.Type.(type) {
		case *pb.GameMessage_Ping:
			a.handlePing(msg.Payload, msg.Addr)

		case *pb.GameMessage_Steer:
			a.handleSteer(msg.Payload, msg.Addr)

		case *pb.GameMessage_Ack:
			a.handleAck(msg.Payload, msg.Addr)

		case *pb.GameMessage_State:
			a.handleState(msg.Payload, msg.Addr)

		case *pb.GameMessage_Announcement:
			a.handleAnnouncement(msg.Payload, msg.Addr)

		case *pb.GameMessage_Discover:
			a.handleDiscoverMsg(msg.Payload, msg.Addr)

		case *pb.GameMessage_Join:
			a.handleJoin(msg.Payload, msg.Addr)

		case *pb.GameMessage_Error:
			a.handleErrorMsg(msg.Payload, msg.Addr)

		case *pb.GameMessage_RoleChange:
			a.handleRoleChangeMsg(msg.Payload, msg.Addr)
		default:
			log.Printf("Unknown message type: %v (%v)", msg.Payload.Type, msg.Payload)
		}
	}
}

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

	a.engine.SetGameState(gameState)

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

func (a *App) cleanupOldGames() {
	a.gamesMutex.Lock()

	changed := false
	now := time.Now()
	expiry := discoveredGameExpirationTime

	for key, game := range a.knownGames {
		if now.Sub(game.lastSeen) > expiry {
			delete(a.knownGames, key)
			changed = true
			log.Printf("Game %s expired", key)
		}
	}

	a.gamesMutex.Unlock()

	if changed {
		a.updateGUIList()
	}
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

func (a *App) sendAnnouncementMulticast() {
	announceGame := a.engine.GetStateSnapshot()
	msg := a.protoBuilder.NewAnnouncementMsg(a.nextSeq(), a.myID, []domain.Game{*announceGame})
	a.network.SendMulticast(msg)
}

func (a *App) sendAnnouncement(to *net.UDPAddr) {
	announceGame := a.engine.GetStateSnapshot()
	msg := a.protoBuilder.NewAnnouncementMsg(a.nextSeq(), a.myID, []domain.Game{*announceGame})
	a.network.Send(msg, to)
}

func (a *App) nextSeq() int64 {
	a.seq++
	return a.seq
}

func generateID() int32 {
	return int32(time.Now().Unix() % 100000)
}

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
			log.Printf("updating gui with %d, snakes = %d(%d)\n", snapshot.StateOrder, len(renderState.Snakes[0].Body), len(snapshot.Snakes[a.myID].Points))
			a.gui.UpdateGameState(renderState)

			for _, deadID := range deadPlayers {
				a.handlePlayerDeath(deadID)
			}

			log.Println("broadcasting state")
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

func (a *App) pingLoop() {
	delayMs := a.config.StateDelayMs / 10
	if delayMs < 10 {
		delayMs = 10
	}

	pingInterval := time.Duration(delayMs) * time.Millisecond
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()

	log.Printf("Ping loop started with interval: %v", pingInterval)

	for {
		select {
		case <-ticker.C:
			myRole := a.role
			masterAddr := a.masterAddr

			playersToCheck := a.engine.GetPlayers()

			now := time.Now()

			if myRole == domain.RoleMaster {
				for _, p := range playersToCheck {
					if p.ID == a.myID || p.Addr == nil {
						continue
					}

					lastSent := a.network.LastSentTo(p.Addr)

					if now.Sub(lastSent) > pingInterval {
						msg := a.protoBuilder.NewPingMessage(a.nextSeq(), a.myID)
						_ = a.network.Send(msg, p.Addr)
					}
				}
			}

			if (myRole == domain.RoleNormal || myRole == domain.RoleDeputy) && masterAddr != nil {
				lastSent := a.network.LastSentTo(masterAddr)

				if now.Sub(lastSent) > pingInterval {
					msg := a.protoBuilder.NewPingMessage(a.nextSeq(), a.myID)
					_ = a.network.Send(msg, masterAddr)
				}
			}

			if myRole == domain.RoleDeputy && masterAddr != nil {
				lastSeen := a.network.LastReceivedFrom(masterAddr)

				timeout := time.Duration(a.config.StateDelayMs) * time.Millisecond * 2

				if !lastSeen.IsZero() && time.Since(lastSeen) > timeout {
					log.Println("MASTER IS DEAD!")
					go a.becomeMaster()
				}
			}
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
