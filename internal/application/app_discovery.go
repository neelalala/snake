package application

import (
	"github.com/neelalala/snake/internal/domain"
	"log"
	"net"
	"time"
)

var discoveredGameExpirationTime = 3 * time.Second

type discoveredGame struct {
	game     *domain.Game
	lastSeen time.Time
	ip       *net.UDPAddr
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
