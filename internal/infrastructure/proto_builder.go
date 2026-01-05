package infrastructure

import (
	"github.com/neelalala/snake/internal/domain"
	pb "github.com/neelalala/snake/pkg/proto"
	"google.golang.org/protobuf/proto"
)

type ProtoBuilder struct{}

func NewProtoBuilder() *ProtoBuilder {
	return &ProtoBuilder{}
}

func (b *ProtoBuilder) NewPingMessage(seq int64, senderID int32) *pb.GameMessage {
	return &pb.GameMessage{
		MsgSeq:   proto.Int64(seq),
		SenderId: proto.Int32(senderID),
		Type: &pb.GameMessage_Ping{
			Ping: &pb.GameMessage_PingMsg{},
		},
	}
}

func (b *ProtoBuilder) NewSteerMsg(seq int64, senderID int32, dir domain.Direction) *pb.GameMessage {
	return &pb.GameMessage{
		MsgSeq:   proto.Int64(seq),
		SenderId: proto.Int32(senderID),
		Type: &pb.GameMessage_Steer{
			Steer: &pb.GameMessage_SteerMsg{
				Direction: b.toProtoDirection(dir).Enum(),
			},
		},
	}
}

func (b *ProtoBuilder) NewAckMsg(seq int64, senderID, receiverID int32) *pb.GameMessage {
	return &pb.GameMessage{
		MsgSeq:     proto.Int64(seq),
		SenderId:   proto.Int32(senderID),
		ReceiverId: proto.Int32(receiverID),
		Type: &pb.GameMessage_Ack{
			Ack: &pb.GameMessage_AckMsg{},
		},
	}
}

func (b *ProtoBuilder) NewStateMsg(seq int64, senderID int32, gameState domain.Game) *pb.GameMessage {
	return &pb.GameMessage{
		MsgSeq:     proto.Int64(seq),
		SenderId:   proto.Int32(senderID),
		ReceiverId: nil,
		Type: &pb.GameMessage_State{
			State: &pb.GameMessage_StateMsg{
				State: &pb.GameState{
					StateOrder: proto.Int32(gameState.StateOrder),
					Snakes:     b.toProtoSnakes(gameState.Snakes),
					Foods:      b.toProtoFoods(gameState.Foods),
					Players:    b.toProtoPlayers(gameState.Players),
				},
			},
		},
	}
}

func (b *ProtoBuilder) NewAnnouncementMsg(seq int64, senderID int32, games []domain.Game) *pb.GameMessage {

	return &pb.GameMessage{
		MsgSeq:   proto.Int64(seq),
		SenderId: proto.Int32(senderID),
		Type: &pb.GameMessage_Announcement{
			Announcement: &pb.GameMessage_AnnouncementMsg{
				Games: b.toProtoGameAnnouncements(games),
			},
		},
	}
}

func (b *ProtoBuilder) NewDiscoveryMsg(seq int64, senderID int32) *pb.GameMessage {
	return &pb.GameMessage{
		MsgSeq:   proto.Int64(seq),
		SenderId: proto.Int32(senderID),
		Type: &pb.GameMessage_Discover{
			Discover: &pb.GameMessage_DiscoverMsg{},
		},
	}
}

func (b *ProtoBuilder) NewJoinMsg(seq int64, name, gameName string, role domain.NodeRole) *pb.GameMessage {
	return &pb.GameMessage{
		MsgSeq: proto.Int64(seq),
		Type: &pb.GameMessage_Join{
			Join: &pb.GameMessage_JoinMsg{
				PlayerType:    pb.PlayerType_HUMAN.Enum(),
				PlayerName:    proto.String(name),
				GameName:      proto.String(gameName),
				RequestedRole: b.toProtoRole(role).Enum(),
			},
		},
	}
}

func (b *ProtoBuilder) NewErrorMsg(seq int64, senderID int32, errorMsg string) *pb.GameMessage {
	return &pb.GameMessage{
		MsgSeq:   proto.Int64(seq),
		SenderId: proto.Int32(senderID),
		Type: &pb.GameMessage_Error{
			Error: &pb.GameMessage_ErrorMsg{
				ErrorMessage: proto.String(errorMsg),
			},
		},
	}
}

func (b *ProtoBuilder) NewRoleChangeMsg(seq int64, senderID, receiverID int32, senderRole, receiverRole domain.NodeRole) *pb.GameMessage {
	return &pb.GameMessage{
		MsgSeq:     proto.Int64(seq),
		SenderId:   proto.Int32(senderID),
		ReceiverId: proto.Int32(receiverID),
		Type: &pb.GameMessage_RoleChange{
			RoleChange: &pb.GameMessage_RoleChangeMsg{
				SenderRole:   b.toProtoRole(senderRole).Enum(),
				ReceiverRole: b.toProtoRole(receiverRole).Enum(),
			},
		},
	}
}

func (b *ProtoBuilder) toProtoConfig(cfg domain.GameConfig) *pb.GameConfig {
	return &pb.GameConfig{
		Width:        proto.Int32(cfg.Width),
		Height:       proto.Int32(cfg.Height),
		FoodStatic:   proto.Int32(cfg.FoodStatic),
		StateDelayMs: proto.Int32(cfg.StateDelayMs),
	}
}

func (b *ProtoBuilder) toProtoDirection(d domain.Direction) pb.Direction {
	switch d {
	case domain.UP:
		return pb.Direction_UP
	case domain.DOWN:
		return pb.Direction_DOWN
	case domain.LEFT:
		return pb.Direction_LEFT
	case domain.RIGHT:
		return pb.Direction_RIGHT
	default:
		return pb.Direction_UP // Fallback
	}
}

func (b *ProtoBuilder) toProtoRole(r domain.NodeRole) pb.NodeRole {
	switch r {
	case domain.RoleNormal:
		return pb.NodeRole_NORMAL
	case domain.RoleMaster:
		return pb.NodeRole_MASTER
	case domain.RoleDeputy:
		return pb.NodeRole_DEPUTY
	case domain.RoleViewer:
		return pb.NodeRole_VIEWER
	default:
		return pb.NodeRole_NORMAL
	}
}

func (b *ProtoBuilder) toProtoPlayerType(t domain.PlayerType) pb.PlayerType {
	switch t {
	case domain.TypeRobot:
		return pb.PlayerType_ROBOT
	default:
		return pb.PlayerType_HUMAN
	}
}

func (b *ProtoBuilder) toProtoPlayers(players map[int32]*domain.Player) *pb.GamePlayers {
	pbPlayers := make([]*pb.GamePlayer, 0, len(players))

	for _, p := range players {
		pbPlayer := &pb.GamePlayer{
			Name:  proto.String(p.Name),
			Id:    proto.Int32(p.ID),
			Role:  b.toProtoRole(p.Role).Enum(),
			Score: proto.Int32(int32(p.Score)),
			Type:  b.toProtoPlayerType(p.Type).Enum(),
		}

		if p.IpAddress != "" {
			pbPlayer.IpAddress = proto.String(p.IpAddress)
		}
		if p.Port != 0 {
			pbPlayer.Port = proto.Int32(int32(p.Port))
		}

		pbPlayers = append(pbPlayers, pbPlayer)
	}
	return &pb.GamePlayers{Players: pbPlayers}
}

func (b *ProtoBuilder) toProtoFoods(foods []domain.Coord) []*pb.GameState_Coord {
	pbFoods := make([]*pb.GameState_Coord, 0, len(foods))
	for _, f := range foods {
		pbFoods = append(pbFoods, &pb.GameState_Coord{
			X: proto.Int32(f.X),
			Y: proto.Int32(f.Y),
		})
	}
	return pbFoods
}

func (b *ProtoBuilder) toProtoSnakes(snakes map[int32]*domain.Snake) []*pb.GameState_Snake {
	pbSnakes := make([]*pb.GameState_Snake, 0, len(snakes))

	for _, s := range snakes {
		pbSnake := &pb.GameState_Snake{
			PlayerId:      proto.Int32(s.PlayerId),
			State:         b.toProtoSnakeState(s.State).Enum(),
			HeadDirection: b.toProtoDirection(s.HeadDirection).Enum(),
			Points:        b.compressSnakePoints(s.Points),
		}
		pbSnakes = append(pbSnakes, pbSnake)
	}
	return pbSnakes
}

func (b *ProtoBuilder) toProtoSnakeState(s domain.SnakeState) pb.GameState_Snake_SnakeState {
	switch s {
	case domain.ZOMBIE:
		return pb.GameState_Snake_ZOMBIE
	default:
		return pb.GameState_Snake_ALIVE
	}
}

func (b *ProtoBuilder) compressSnakePoints(points []domain.Coord) []*pb.GameState_Coord {
	if len(points) == 0 {
		return nil
	}

	result := make([]*pb.GameState_Coord, 0)

	head := points[0]
	result = append(result, &pb.GameState_Coord{
		X: proto.Int32(head.X),
		Y: proto.Int32(head.Y),
	})

	if len(points) == 1 {
		return result
	}

	currDx, currDy := getToroidalDelta(points[0], points[1])

	for i := 1; i < len(points)-1; i++ {
		nextDx, nextDy := getToroidalDelta(points[i], points[i+1])
		if nextDx == sign(currDx) && nextDy == sign(currDy) {
			currDx += nextDx
			currDy += nextDy
		} else {
			result = append(result, &pb.GameState_Coord{
				X: proto.Int32(currDx),
				Y: proto.Int32(currDy),
			})

			currDx = nextDx
			currDy = nextDy
		}
	}

	result = append(result, &pb.GameState_Coord{
		X: proto.Int32(currDx),
		Y: proto.Int32(currDy),
	})

	return result
}

func getToroidalDelta(from, to domain.Coord) (int32, int32) {
	dx := to.X - from.X
	dy := to.Y - from.Y

	if dx > 1 {
		dx = -1
	} else if dx < -1 {
		dx = 1
	}

	if dy > 1 {
		dy = -1
	} else if dy < -1 {
		dy = 1
	}

	return dx, dy
}

func (b *ProtoBuilder) toProtoGameAnnouncements(games []domain.Game) []*pb.GameAnnouncement {
	pbGames := make([]*pb.GameAnnouncement, 0, len(games))

	for _, g := range games {
		pbGames = append(pbGames, &pb.GameAnnouncement{
			Players:  b.toProtoPlayers(g.Players),
			Config:   b.toProtoConfig(g.Config),
			CanJoin:  proto.Bool(g.CanJoin),
			GameName: proto.String(g.Name),
		})
	}

	return pbGames
}
