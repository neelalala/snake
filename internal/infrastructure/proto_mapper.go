package infrastructure

import (
	"github.com/neelalala/snake/internal/domain"
	pb "github.com/neelalala/snake/pkg/proto"
)

type ProtoMapper struct{}

func NewProtoMapper() *ProtoMapper {
	return &ProtoMapper{}
}

func (m *ProtoMapper) ToDomainGame(pbState *pb.GameState, config domain.GameConfig) *domain.Game {
	players := m.toDomainPlayers(pbState.GetPlayers())

	foods := make([]domain.Coord, 0, len(pbState.GetFoods()))
	for _, f := range pbState.GetFoods() {
		foods = append(foods, domain.Coord{
			X: f.GetX(),
			Y: f.GetY(),
		})
	}

	snakes := make(map[int32]*domain.Snake)
	for _, s := range pbState.GetSnakes() {
		ds := m.toDomainSnake(s, config.Width, config.Height)
		snakes[ds.PlayerId] = ds
		//snakes = append(snakes, m.toDomainSnake(s, config.Width, config.Height))
	}

	return &domain.Game{
		StateOrder: pbState.GetStateOrder(),
		Snakes:     snakes,
		Foods:      foods,
		Players:    players,
		Config:     config,
	}
}

func (m *ProtoMapper) ToDomainGames(announcement *pb.GameMessage_AnnouncementMsg) []domain.Game {
	domainGames := make([]domain.Game, 0, len(announcement.GetGames()))

	for _, g := range announcement.GetGames() {
		config := m.toDomainConfig(g.GetConfig())

		domainGames = append(domainGames, domain.Game{
			Name:    g.GetGameName(),
			CanJoin: g.GetCanJoin(),
			Config:  config,
			Players: m.toDomainPlayers(g.GetPlayers()),
		})
	}
	return domainGames
}

func (m *ProtoMapper) ToDomainDirection(dir pb.Direction) domain.Direction {
	switch dir {
	case pb.Direction_UP:
		return domain.UP
	case pb.Direction_DOWN:
		return domain.DOWN
	case pb.Direction_LEFT:
		return domain.LEFT
	case pb.Direction_RIGHT:
		return domain.RIGHT
	default:
		return domain.UP
	}
}

func (m *ProtoMapper) toDomainConfig(cfg *pb.GameConfig) domain.GameConfig {
	return domain.GameConfig{
		Width:        cfg.GetWidth(),
		Height:       cfg.GetHeight(),
		FoodStatic:   cfg.GetFoodStatic(),
		StateDelayMs: cfg.GetStateDelayMs(),
	}
}

func (m *ProtoMapper) toDomainPlayers(pbPlayers *pb.GamePlayers) map[int32]*domain.Player {
	players := make(map[int32]*domain.Player)
	for _, p := range pbPlayers.GetPlayers() {
		players[p.GetId()] = &domain.Player{
			ID:        p.GetId(),
			Name:      p.GetName(),
			Role:      m.toDomainRole(p.GetRole()),
			Score:     int(p.GetScore()), // domain.Player.Score обычно int
			Type:      m.toDomainPlayerType(p.GetType()),
			IpAddress: p.GetIpAddress(),
			Port:      int(p.GetPort()),
		}
	}
	return players
}

func (m *ProtoMapper) toDomainSnake(s *pb.GameState_Snake, w, h int32) *domain.Snake {
	fullPoints := m.unfoldSnakePoints(s.GetPoints(), w, h)

	return &domain.Snake{
		PlayerId:      s.GetPlayerId(),
		State:         m.toDomainSnakeState(s.GetState()),
		HeadDirection: m.toDomainDirection(s.GetHeadDirection()),
		Points:        fullPoints,
	}
}

func (m *ProtoMapper) unfoldSnakePoints(points []*pb.GameState_Coord, w, h int32) []domain.Coord {
	if len(points) == 0 {
		return nil
	}

	result := make([]domain.Coord, 0)

	currX := points[0].GetX()
	currY := points[0].GetY()
	result = append(result, domain.Coord{X: currX, Y: currY})

	for i := 1; i < len(points); i++ {
		offset := points[i]
		dx := offset.GetX()
		dy := offset.GetY()

		sx := sign(dx)
		sy := sign(dy)

		stepsX := abs(dx)
		stepsY := abs(dy)

		for j := int32(0); j < stepsX; j++ {
			currX = (currX + sx + w) % w
			result = append(result, domain.Coord{X: currX, Y: currY})
		}

		for j := int32(0); j < stepsY; j++ {
			currY = (currY + sy + h) % h
			result = append(result, domain.Coord{X: currX, Y: currY})
		}
	}

	return result
}

func (m *ProtoMapper) toDomainDirection(d pb.Direction) domain.Direction {
	switch d {
	case pb.Direction_UP:
		return domain.UP
	case pb.Direction_DOWN:
		return domain.DOWN
	case pb.Direction_LEFT:
		return domain.LEFT
	case pb.Direction_RIGHT:
		return domain.RIGHT
	default:
		return domain.UP
	}
}

func (m *ProtoMapper) toDomainRole(r pb.NodeRole) domain.NodeRole {
	switch r {
	case pb.NodeRole_NORMAL:
		return domain.RoleNormal
	case pb.NodeRole_MASTER:
		return domain.RoleMaster
	case pb.NodeRole_DEPUTY:
		return domain.RoleDeputy
	case pb.NodeRole_VIEWER:
		return domain.RoleViewer
	default:
		return domain.RoleNormal
	}
}

func (m *ProtoMapper) toDomainPlayerType(t pb.PlayerType) domain.PlayerType {
	if t == pb.PlayerType_ROBOT {
		return domain.TypeRobot
	}
	return domain.TypeHuman
}

func (m *ProtoMapper) toDomainSnakeState(s pb.GameState_Snake_SnakeState) domain.SnakeState {
	if s == pb.GameState_Snake_ZOMBIE {
		return domain.ZOMBIE
	}
	return domain.ALIVE
}

func sign(x int32) int32 {
	if x > 0 {
		return 1
	}
	if x < 0 {
		return -1
	}
	return 0
}

func abs(x int32) int32 {
	if x < 0 {
		return -x
	}
	return x
}
