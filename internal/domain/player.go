package domain

import "net"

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
	ID    int32
	Name  string
	Score int

	IpAddress string
	Port      int

	Addr *net.UDPAddr

	Role NodeRole
	Type PlayerType

	IsAlive bool
}

func (p *Player) IsMaster() bool {
	return p.Role == RoleMaster
}

func (p *Player) IsViewer() bool {
	return p.Role == RoleViewer
}

func (p *Player) UpdateAddress(addr *net.UDPAddr) {
	p.Addr = addr
	p.IpAddress = addr.IP.String()
	p.Port = addr.Port
}
