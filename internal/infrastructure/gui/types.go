package gui

import (
	"github.com/neelalala/snake/internal/domain"
	"sort"
)

type GameSettings struct {
	PlayerName string
	GameName   string
	Width      int
	Height     int
	Food       int
	DelayMs    int
}

type Game struct {
	Key     string
	Name    string
	Players int
	Size    string // "width x height"
	CanJoin bool
}

type Config struct {
	MasterName string
	Size       string
	Food       string
}

type Events struct {
	OnNewGame   func(config domain.GameConfig, playerName, gameName string)
	OnExit      func()
	OnJoinGame  func(gameKey, myName string)
	OnChangeDir func(d domain.Direction)
}

type Point struct {
	X, Y int
}

type Snake struct {
	Body []Point
	IsMe bool
}

type Player struct {
	Name     string
	Score    int
	IsMe     bool
	IsMaster bool
	IsDeputy bool
}

type GameState struct {
	Width   int
	Height  int
	Snakes  []Snake
	Food    []Point
	Players []Player
}

func DomainToGUIState(
	config domain.GameConfig,
	snakes map[int32]*domain.Snake,
	foods []domain.Coord,
	players map[int32]*domain.Player,
	myID int32,
) GameState {
	guiSnakes := make([]Snake, 0, len(snakes))
	for _, s := range snakes {
		body := make([]Point, len(s.Points))
		for i, p := range s.Points {
			body[i] = Point{X: int(p.X), Y: int(p.Y)}
		}

		guiSnakes = append(guiSnakes, Snake{
			Body: body,
			IsMe: s.PlayerId == myID,
		})
	}

	guiFood := make([]Point, len(foods))
	for i, f := range foods {
		guiFood[i] = Point{X: int(f.X), Y: int(f.Y)}
	}

	guiPlayers := make([]Player, 0, len(players))
	for _, p := range players {
		if p.Role == domain.RoleViewer {
			continue
		}

		guiPlayers = append(guiPlayers, Player{
			Name:     p.Name,
			Score:    p.Score,
			IsMe:     p.ID == myID,
			IsMaster: p.Role == domain.RoleMaster,
			IsDeputy: p.Role == domain.RoleDeputy,
		})
	}

	sort.Slice(guiPlayers, func(i, j int) bool {
		if guiPlayers[i].Score != guiPlayers[j].Score {
			return guiPlayers[i].Score > guiPlayers[j].Score
		}

		return guiPlayers[i].Name < guiPlayers[j].Name
	})

	return GameState{
		Width:   int(config.Width),
		Height:  int(config.Height),
		Snakes:  guiSnakes,
		Food:    guiFood,
		Players: guiPlayers,
	}
}

func settingsToDomainConfig(settings GameSettings) domain.GameConfig {
	return domain.GameConfig{
		Width:        int32(settings.Width),
		Height:       int32(settings.Height),
		FoodStatic:   int32(settings.Food),
		StateDelayMs: int32(settings.DelayMs),
	}
}
