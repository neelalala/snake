package application

import (
	"context"
	"github.com/neelalala/snake/internal/domain"
	"github.com/neelalala/snake/internal/infrastructure"
	"github.com/neelalala/snake/internal/infrastructure/ui/gui"
	pb "github.com/neelalala/snake/pkg/proto"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

type App struct {
	config       domain.GameConfig
	network      *infrastructure.NetworkManager
	gui          *gui.GameWindow
	protoBuilder *infrastructure.ProtoBuilder
	protoMapper  *infrastructure.ProtoMapper

	seq        atomic.Int64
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
	return a.seq.Add(1)
}

func generateID() int32 {
	return int32(time.Now().Unix() % 100000)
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
