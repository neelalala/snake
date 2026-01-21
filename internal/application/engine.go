package application

import (
	"github.com/neelalala/snake/internal/domain"
	"math/rand"
	"sync"
)

type Engine struct {
	mu   sync.RWMutex
	game *domain.Game
}

func NewEngine() *Engine {
	return &Engine{}
}

func (e *Engine) StartNewGame(name string, cfg domain.GameConfig) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.game = domain.NewGame(name, cfg)
}

func (e *Engine) SetGameState(newState *domain.Game) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.game != nil && newState.StateOrder < e.game.StateOrder {
		return false
	}
	newState.RebuildGrid()
	e.game = newState
	return true
}

func (e *Engine) GetStateSnapshot() *domain.Game {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.game == nil {
		return nil
	}

	return e.game.DeepCopy()
}

func (e *Engine) Update() (deadIDs []int32) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.game == nil {
		return nil
	}

	return e.game.Update()
}

func (e *Engine) Steer(playerID int32, dir domain.Direction) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.game == nil {
		return
	}
	if snake, ok := e.game.Snakes[playerID]; ok {
		snake.Turn(dir)
	}
}

func (e *Engine) AddOrUpdatePlayer(player *domain.Player) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.game == nil {
		return
	}
	e.game.Players[player.ID] = player
}

func (e *Engine) RemovePlayer(playerID int32) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.game == nil {
		return
	}
	delete(e.game.Players, playerID)

	if snake, ok := e.game.Snakes[playerID]; ok {
		snake.State = domain.ZOMBIE
	}
}

func (e *Engine) GetPlayer(playerID int32) (*domain.Player, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.game == nil {
		return nil, false
	}

	p, exists := e.game.Players[playerID]
	return p, exists
}

func (e *Engine) GetPlayers() map[int32]*domain.Player {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.game == nil {
		return nil
	}

	players := make(map[int32]*domain.Player, len(e.game.Players))
	for id, player := range e.game.Players {
		players[id] = player
	}
	return players
}

func (e *Engine) SpawnFood() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.game != nil {
		e.game.SpawnFood()
	}
}

func (e *Engine) SpawnSnake(playerID int32) {
	x := rand.Int31n(e.game.Config.Width)
	y := rand.Int31n(e.game.Config.Height)

	dirs := []domain.Direction{domain.UP, domain.DOWN, domain.LEFT, domain.RIGHT}
	d := dirs[rand.Intn(len(dirs))]

	head := domain.Coord{X: x, Y: y}

	snake := domain.NewSnake(playerID, head, d)

	e.game.Snakes[playerID] = snake
}

func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.game = nil
}
