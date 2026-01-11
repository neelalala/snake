package domain

import (
	"net"
	"time"
)

type NodeRole int
type PlayerType int

const (
	RoleNormal NodeRole = 0
	RoleMaster NodeRole = 1
	RoleDeputy NodeRole = 2
	RoleViewer NodeRole = 3
)

const (
	TypeHuman PlayerType = 0
	TypeRobot PlayerType = 1
)

type Player struct {
	Name  string
	ID    int32
	Role  NodeRole
	Type  PlayerType
	Score int

	// infrastructure fields in domain...
	Addr            *net.UDPAddr
	LastSeen        time.Time
	LastSteerMsgSeq int64
}

func (p *Player) IsMaster() bool {
	return p.Role == RoleMaster
}

func (p *Player) IsViewer() bool {
	return p.Role == RoleViewer
}

func (p *Player) UpdateAddress(addr *net.UDPAddr) {
	p.Addr = addr
}
