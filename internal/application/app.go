package application

import (
	"context"
	"fmt"
	"github.com/neelalala/snake/internal/domain"
	"github.com/neelalala/snake/internal/infrastructure"
	"github.com/neelalala/snake/internal/infrastructure/ui/gui"
	pb "github.com/neelalala/snake/pkg/proto"
	"log"
	"math/rand"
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

	seq    int64
	myID   int32
	myName string
	role   domain.NodeRole

	masterAddr *net.UDPAddr

	gamesMutex sync.Mutex
	knownGames map[string]discoveredGame

	stateMutex sync.RWMutex
	game       *domain.Game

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
		knownGames:   make(map[string]discoveredGame),
		lastSteer:    make(map[int32]int64),
		role:         domain.RoleNormal,
		myID:         generateID(),
		myName:       name,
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

		a.stateMutex.Lock()
		a.role = domain.RoleMaster
		a.masterAddr = nil
		a.game = domain.NewGame(a.config)

		me := &domain.Player{
			Name: a.myName,
			ID:   a.myID,
			Role: domain.RoleMaster,
			Type: domain.TypeHuman,
		}

		a.game.Players[me.ID] = me
		a.lastSteer = make(map[int32]int64)

		a.spawnSnake(a.myID)

		a.game.SpawnFood()
		a.stateMutex.Unlock()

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
			a.stateMutex.Lock()
			if a.game != nil {
				if snake, ok := a.game.Snakes[a.myID]; ok {
					snake.Turn(d)
				}
			}
			a.stateMutex.Unlock()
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
	a.stateMutex.Lock()
	defer a.stateMutex.Unlock()
	if a.game == nil {
		return
	}

	player, playerExists := a.game.Players[senderID]
	if !playerExists {
		return
	}

	if seq <= a.lastSteer[player.ID] {
		return
	}

	a.lastSteer[player.ID] = seq

	if snake, ok := a.game.Snakes[senderID]; ok {
		snake.Turn(dir)
	}
}

func (a *App) handleAck(msg *pb.GameMessage, addr *net.UDPAddr) {
	a.network.ProcessAck(msg.GetMsgSeq(), addr)

	recId := msg.GetReceiverId()
	a.stateMutex.Lock()
	if recId != 0 {
		if a.myID != recId {
			a.myID = recId
		}

		a.masterAddr = addr

		if a.role == domain.RoleViewer {
			a.role = domain.RoleNormal
		}
	}
	a.stateMutex.Unlock()
}

func (a *App) handleState(msg *pb.GameMessage, addr *net.UDPAddr) {
	newOrder := msg.GetState().GetState().GetStateOrder()

	a.stateMutex.RLock()
	if a.game != nil && newOrder < a.game.StateOrder {
		a.stateMutex.RUnlock()
		return
	}
	cfg := a.config
	myID := a.myID
	a.stateMutex.RUnlock()

	gameState := a.protoMapper.ToDomainGame(msg.GetState().State, cfg)

	a.stateMutex.Lock()

	if a.game == nil {
		a.game = domain.NewGame(cfg)
	}

	a.game.Players = gameState.Players
	a.game.Foods = gameState.Foods
	a.game.Snakes = make(map[int32]*domain.Snake)
	for _, s := range gameState.Snakes {
		a.game.Snakes[s.PlayerId] = s
	}
	a.stateMutex.Unlock()

	renderState := gui.DomainToGUIState(
		gameState.Config,
		gameState.Snakes,
		gameState.Foods,
		gameState.Players,
		myID,
	)

	if gameState.Config.Width == 0 || gameState.Config.Height == 0 {
		log.Println("WARNING: Received State with 0x0 Config! Rendering skipped.")
	} else {
		a.gui.UpdateGameState(renderState)
	}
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
		if a.game == nil {
			return
		}
		a.stateMutex.Lock()

		var existingPlayerID int32 = 0
		for id, p := range a.game.Players {
			if p.Addr != nil && p.Addr.String() == addr.String() {
				existingPlayerID = id
				break
			}
		}

		if existingPlayerID != 0 {
			p := a.game.Players[existingPlayerID]

			if p.Role == domain.RoleViewer {
				log.Printf("Viewer %d respawning...", existingPlayerID)

				p.Role = domain.RoleNormal
				p.Score = 0
				p.Name = msg.GetJoin().GetPlayerName()

				a.spawnSnake(existingPlayerID)
				a.stateMutex.Unlock()

				ack := a.protoBuilder.NewAckMsg(msg.GetMsgSeq(), a.myID, existingPlayerID)
				a.network.Send(ack, addr)
				return
			} else {
				a.stateMutex.Unlock()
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

		a.game.Players[newPlayerID] = newPlayer
		a.spawnSnake(newPlayerID)
		a.stateMutex.Unlock()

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
		a.stateMutex.Lock()
		a.masterAddr = addr
		if a.game != nil {
			if p, ok := a.game.Players[senderID]; ok {
				p.Role = domain.RoleMaster
			}
		}
		a.stateMutex.Unlock()
	}

	if receiverRole == pb.NodeRole_MASTER {
		log.Println("I am a master now")

		a.stateMutex.Lock()
		a.role = domain.RoleMaster
		a.masterAddr = nil
		a.deputyID = 0

		if a.game != nil {
			delete(a.game.Players, senderID)
			delete(a.game.Snakes, senderID)
		}

		ctx, cancel := context.WithCancel(context.Background())
		a.cancelGame = cancel
		go a.runGameLoop(ctx)

		a.assignDeputy()
		a.stateMutex.Unlock()
		return
	}

	if receiverRole == pb.NodeRole_DEPUTY {
		log.Println("I am a deputy now")
		a.stateMutex.Lock()
		a.role = domain.RoleDeputy
		a.stateMutex.Unlock()
		return
	}

	if receiverRole == pb.NodeRole_VIEWER {
		log.Println("I died, mow I am a viewer now")
		a.stateMutex.Lock()
		a.role = domain.RoleViewer
		a.stateMutex.Unlock()
		return
	}

	if senderRole == pb.NodeRole_VIEWER {
		if a.role == domain.RoleMaster {
			a.stateMutex.Lock()
			if a.game != nil {
				delete(a.game.Snakes, senderID)
				delete(a.game.Players, senderID)

				log.Printf("Player %d left the game.", senderID)

				if senderID == a.deputyID {
					a.assignDeputy()
				}
			}
			a.stateMutex.Unlock()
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
	announceGame := a.getGame()
	msg := a.protoBuilder.NewAnnouncementMsg(a.nextSeq(), a.myID, []domain.Game{announceGame})
	a.network.SendMulticast(msg)
}

func (a *App) sendAnnouncement(to *net.UDPAddr) {
	announceGame := a.getGame()
	msg := a.protoBuilder.NewAnnouncementMsg(a.nextSeq(), a.myID, []domain.Game{announceGame})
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

			a.stateMutex.Lock()

			deadPlayers := a.game.Update()

			snakesList := make(map[int32]*domain.Snake)
			for _, s := range a.game.Snakes {
				snakesList[s.PlayerId] = s
			}

			snapshot := domain.Game{
				Config:     a.config,
				Players:    a.game.Players,
				Snakes:     snakesList,
				Foods:      a.game.Foods,
				StateOrder: a.game.StateOrder,
			}
			stateMsg := a.protoBuilder.NewStateMsg(a.nextSeq(), a.myID, snapshot)

			renderState := gui.DomainToGUIState(
				a.config,
				snakesList,
				a.game.Foods,
				a.game.Players,
				a.myID,
			)
			a.gui.UpdateGameState(renderState)

			a.stateMutex.Unlock()

			for _, deadID := range deadPlayers {
				a.handlePlayerDeath(deadID)
			}

			a.broadcastState(stateMsg)
		}
	}
}

func (a *App) handlePlayerDeath(deadID int32) {
	a.stateMutex.Lock()
	defer a.stateMutex.Unlock()
	if a.game == nil {
		return
	}

	player, exists := a.game.Players[deadID]
	if !exists {
		return
	}

	log.Printf("Player %d died, becoming VIEWER", deadID)

	player.Role = domain.RoleViewer
	player.Score = 0

	if deadID == a.deputyID {
		log.Printf("Deputy %d died. Resetting deputy.", deadID)
		a.deputyID = 0
	}

	if deadID != a.myID {
		msg := a.protoBuilder.NewRoleChangeMsg(a.nextSeq(), a.myID, player.ID, domain.RoleMaster, domain.RoleViewer)
		a.network.Send(msg, player.Addr)
	} else {
		// TODO master died
	}

	if a.deputyID == 0 {
		a.assignDeputy()
	}
}

func (a *App) spawnSnake(playerID int32) {
	x := rand.Int31n(a.config.Width)
	y := rand.Int31n(a.config.Height)

	dirs := []domain.Direction{domain.UP, domain.DOWN, domain.LEFT, domain.RIGHT}
	d := dirs[rand.Intn(len(dirs))]

	head := domain.Coord{X: x, Y: y}

	snake := domain.NewSnake(playerID, head, d)

	a.game.Snakes[playerID] = snake
}

func (a *App) getGame() domain.Game {
	a.stateMutex.RLock()
	defer a.stateMutex.RUnlock()

	if a.game == nil {
		return *domain.NewGame(a.config)
	}
	playersCopy := make(map[int32]*domain.Player, len(a.game.Players))
	for k, v := range a.game.Players {
		playersCopy[k] = v
	}

	announceGame := domain.Game{
		Name:    fmt.Sprintf("%s's game", a.myName),
		CanJoin: true,
		Config:  a.config,
		Players: playersCopy,
	}

	return announceGame
}

func (a *App) LeaveGame() {
	a.stateMutex.Lock()
	defer a.stateMutex.Unlock()

	if a.role == domain.RoleMaster {
		a.handleMasterExit()
	}

	a.role = domain.RoleNormal
	a.masterAddr = nil
	a.lastSteer = make(map[int32]int64)
	a.game = nil

	a.myID = generateID()

	log.Println("Left previous game, state reset.")
}

func (a *App) assignDeputy() {
	if a.game == nil {
		return
	}
	if p, ok := a.game.Players[a.deputyID]; ok && p.Role == domain.RoleDeputy {
		return
	}

	a.deputyID = 0

	for pid, p := range a.game.Players {
		if pid != a.myID && p.Role == domain.RoleNormal {
			a.deputyID = pid
			msg := a.protoBuilder.NewRoleChangeMsg(a.nextSeq(), a.myID, a.deputyID, domain.RoleMaster, domain.RoleDeputy)
			a.network.Send(msg, p.Addr)

			log.Printf("Assigned new Deputy: %d (%s)", pid, p.Name)
			return
		}
	}
	log.Println("No suitable candidate for Deputy found.")
}

func (a *App) handleMasterExit() {
	if a.deputyID != 0 {
		deputy, ok := a.game.Players[a.deputyID]
		if ok && deputy.Addr != nil {
			log.Printf("Transferring Master role to Deputy %d (%s)", deputy.ID, deputy.Name)

			msg := a.protoBuilder.NewRoleChangeMsg(
				a.nextSeq(),
				a.myID,
				a.deputyID,
				domain.RoleMaster,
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
	a.stateMutex.Lock()
	defer a.stateMutex.Unlock()

	now := time.Now()
	for id, p := range a.game.Players {
		if id == a.myID {
			continue
		}

		lastSeen := a.network.LastReceivedFrom(p.Addr)
		if now.Sub(lastSeen) > timeout {
			log.Printf("Player %d (%s) timed out. Removing.", id, p.Name)

			if a.game != nil {
				if snake, exists := a.game.Snakes[id]; exists {
					snake.State = domain.ZOMBIE
				}
			}

			delete(a.game.Players, id)

			if id == a.deputyID {
				a.deputyID = 0
			}
		}
	}
	players := 0
	for _, p := range a.game.Players {
		if p.Role != domain.RoleViewer {
			players++
		}
	}

	if a.deputyID == 0 && players > 1 {
		a.assignDeputy()
	}
}

func (a *App) broadcastState(msg *pb.GameMessage) {
	a.stateMutex.RLock()
	defer a.stateMutex.RUnlock()

	for pID, p := range a.game.Players {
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
			a.stateMutex.RLock()
			if a.game == nil {
				a.stateMutex.RUnlock()
				continue
			}

			myRole := a.role
			masterAddr := a.masterAddr

			playersToCheck := make([]*domain.Player, 0, len(a.game.Players))
			for _, p := range a.game.Players {
				playersToCheck = append(playersToCheck, p)
			}
			a.stateMutex.RUnlock()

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
	a.stateMutex.Lock()

	if a.role == domain.RoleMaster {
		a.stateMutex.Unlock()
		return
	}

	log.Println("--- PROMOTING SELF TO MASTER ---")

	a.role = domain.RoleMaster
	oldMasterAddr := a.masterAddr
	a.masterAddr = nil

	var oldMasterID int32 = 0
	if oldMasterAddr != nil {
		for id, p := range a.game.Players {
			if p.Addr != nil && p.Addr.String() == oldMasterAddr.String() {
				oldMasterID = id
				break
			}
		}
	}

	if oldMasterID != 0 {
		log.Printf("Marking old master (ID: %d) as ZOMBIE", oldMasterID)
		delete(a.game.Players, oldMasterID)

		if a.game != nil {
			if snake, ok := a.game.Snakes[oldMasterID]; ok {
				snake.State = domain.ZOMBIE
			}
		}
	}

	a.deputyID = 0
	for id, p := range a.game.Players {
		if id != a.myID && p.Role == domain.RoleNormal {
			a.deputyID = id
			p.Role = domain.RoleDeputy
			log.Printf("Appointing new Deputy locally: %d", id)
			break
		}
	}

	type msgToSend struct {
		addr *net.UDPAddr
		msg  *pb.GameMessage
	}
	var messages []msgToSend

	for id, p := range a.game.Players {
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

		messages = append(messages, msgToSend{addr: p.Addr, msg: pbMsg})
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.cancelGame = cancel

	a.stateMutex.Unlock()

	go a.runGameLoop(ctx)

	for _, m := range messages {
		a.network.Send(m.msg, m.addr)
	}
}
