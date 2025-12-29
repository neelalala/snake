package application

import (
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

	seq  int64
	myID int32
	role domain.NodeRole

	gamesMutex sync.Mutex
	knownGames map[string]discoveredGame

	playersMutex sync.RWMutex
	players      map[int32]*domain.Player
}

func NewApp(cfg domain.GameConfig, net *infrastructure.NetworkManager, ui *gui.GameWindow) *App {
	return &App{
		config:       cfg,
		network:      net,
		gui:          ui,
		protoBuilder: infrastructure.NewProtoBuilder(),
		protoMapper:  infrastructure.NewProtoMapper(),
		knownGames:   make(map[string]discoveredGame),
		players:      make(map[int32]*domain.Player),
		role:         domain.RoleNormal,
		myID:         generateID(),
	}
}

func (a *App) Run() {
	a.network.Start()
	a.bindGUIEvents()

	go a.discoveryLoop()
	go a.messageLoop()

	a.gui.Run()
}

func (a *App) bindGUIEvents() {
	a.gui.SetOnNewGame(func() {
		log.Println("Starting new game as MASTER...")
		a.role = domain.RoleMaster

		a.gamesMutex.Lock()
		a.knownGames = make(map[string]discoveredGame)
		a.gui.UpdateGamesList(nil)
		a.gamesMutex.Unlock()
	})

	a.gui.SetOnJoinGame(func(gameKey string) {
		a.gamesMutex.Lock()
		discGame, ok := a.knownGames[gameKey]
		a.gamesMutex.Unlock()

		if !ok {
			log.Printf("Game %s not found locally", gameKey)
			return
		}

		a.config.Width = discGame.game.Config.Width
		a.config.Height = discGame.game.Config.Height

		addr, err := net.ResolveUDPAddr("udp", gameKey)
		if err != nil {
			log.Printf("Invalid address: %v", err)
			return
		}

		log.Printf("Joining game %s (%s)...", discGame.game.Name, gameKey)

		msg := a.protoBuilder.NewJoinMsg(
			a.nextSeq(),
			"Player_"+fmt.Sprint(a.myID),
			discGame.game.Name,
			pb.NodeRole_NORMAL,
		)
		a.network.Send(msg, addr)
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

func (a *App) cleanupOldGames() {
	a.gamesMutex.Lock()
	defer a.gamesMutex.Unlock()

	changed := false
	now := time.Now()
	expiry := 3 * time.Second

	for key, game := range a.knownGames {
		if now.Sub(game.lastSeen) > expiry {
			delete(a.knownGames, key)
			changed = true
			log.Printf("Game %s expired", key)
		}
	}

	if changed {
		a.updateGUIList()
	}
}

func (a *App) messageLoop() {
	for msg := range a.network.IncomingMessages() {
		if msg.Payload.GetSenderId() == a.myID {
			continue
		}

		switch t := msg.Payload.Type.(type) {
		case *pb.GameMessage_Ping:
			log.Printf("Ping message (not implemented)")

		case *pb.GameMessage_Steer:
			log.Printf("Steer message (not implemented)")

		case *pb.GameMessage_Ack:
			recId := msg.Payload.GetReceiverId()
			if a.role == domain.RoleNormal && recId != 0 {
				log.Printf("Joined successfully! My new ID: %d", recId)
				a.myID = recId
			}

		case *pb.GameMessage_State:
			log.Printf("State message (not implemented)")

		case *pb.GameMessage_Announcement:
			a.handleAnnouncement(t.Announcement, msg.Addr)

		case *pb.GameMessage_Discover:
			if a.role == domain.RoleMaster {
				a.sendAnnouncement(msg.Addr)
			}

		case *pb.GameMessage_Join:
			if a.role == domain.RoleMaster {
				log.Printf("Received JOIN from %s", msg.Addr)
				a.handleJoin(t.Join, msg.Addr, msg.Payload.GetMsgSeq())
			}

		case *pb.GameMessage_Error:
			log.Printf("Error: %s", t.Error.GetErrorMessage())

		case *pb.GameMessage_RoleChange:
			log.Printf("Role change message (not implemented)")
		}
	}
}

func (a *App) handleAnnouncement(ann *pb.GameMessage_AnnouncementMsg, addr *net.UDPAddr) {
	domainGames := a.protoMapper.ToDomainGames(ann)
	if len(domainGames) == 0 {
		return
	}

	game := domainGames[0]
	key := addr.String()

	a.gamesMutex.Lock()
	defer a.gamesMutex.Unlock()

	a.knownGames[key] = discoveredGame{
		lastSeen: time.Now(),
		game:     &game,
		ip:       addr,
	}

	a.updateGUIList()
}

func (a *App) handleJoin(joinMsg *pb.GameMessage_JoinMsg, addr *net.UDPAddr, msgSeq int64) {
	newPlayerID := generateID()

	newPlayer := &domain.Player{
		ID:        newPlayerID,
		Name:      joinMsg.GetPlayerName(),
		Role:      domain.RoleNormal,
		Type:      domain.TypeHuman,
		Score:     0,
		IpAddress: addr.IP.String(),
		Port:      addr.Port,
		Addr:      addr,
	}

	// 3. Добавляем к себе в список
	// (Позже тут будет логика спавна змеи: a.gameField.AddSnake(...))
	a.playersMutex.Lock()
	a.players[newPlayerID] = newPlayer
	a.playersMutex.Unlock()

	log.Printf("Added new player: %s (ID: %d)", newPlayer.Name, newPlayer.ID)

	ack := a.protoBuilder.NewAckMsg(msgSeq, a.myID, newPlayerID)
	a.network.Send(ack, addr)
}

func (a *App) updateGUIList() {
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
	a.gui.UpdateGamesList(list)
}

func (a *App) sendAnnouncementMulticast() {
	fakeGame := domain.Game{
		Name:    fmt.Sprintf("Master Server %d", a.myID),
		CanJoin: true,
		Config:  a.config,
		Players: map[int32]*domain.Player{a.myID: {Name: "Master"}},
	}
	msg := a.protoBuilder.NewAnnouncementMsg(a.nextSeq(), a.myID, []domain.Game{fakeGame})
	a.network.SendMulticast(msg)
}

func (a *App) sendAnnouncement(to *net.UDPAddr) {
	fakeGame := domain.Game{
		Name:    fmt.Sprintf("Master Server %d", a.myID),
		CanJoin: true,
		Config:  a.config,
		Players: map[int32]*domain.Player{a.myID: {Name: "Master"}},
	}
	msg := a.protoBuilder.NewAnnouncementMsg(a.nextSeq(), a.myID, []domain.Game{fakeGame})
	a.network.Send(msg, to)
}

func (a *App) nextSeq() int64 {
	a.seq++
	return a.seq
}

func generateID() int32 {
	return int32(time.Now().UnixNano() % 100000)
}
