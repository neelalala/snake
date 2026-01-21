package domain

import "math/rand"

type CellType uint8

const (
	CellEmpty CellType = iota
	CellFood
	CellSnake
)

type Cell struct {
	Type     CellType
	PlayerID int32
}

type Game struct {
	Config     GameConfig
	Name       string
	CanJoin    bool
	StateOrder int32
	Snakes     map[int32]*Snake
	Foods      []Coord
	Players    map[int32]*Player

	grid [][]Cell
}

func NewGame(name string, config GameConfig) *Game {
	g := &Game{
		Name:       name,
		Config:     config,
		CanJoin:    true,
		Snakes:     make(map[int32]*Snake),
		Foods:      make([]Coord, 0, config.FoodStatic+1),
		StateOrder: 0,
		Players:    make(map[int32]*Player),
		grid:       make([][]Cell, config.Height),
	}
	for y := range g.grid {
		g.grid[y] = make([]Cell, config.Width)
	}

	g.SpawnFood()

	return g
}

func (g *Game) Update() (deadIDs []int32) {
	headsMap := make(map[Coord][]int32)
	g.StateOrder++

	ateFood := make(map[int32]struct{})
	foodsToRemove := make(map[Coord]struct{})

	nextHeads := make(map[int32]Coord)

	// Get next heads position, check food
	for id, snake := range g.Snakes {
		head := snake.GetNextHead()
		head = g.toroid(head)
		nextHeads[id] = head

		headsMap[head] = append(headsMap[head], id)

		for _, food := range g.Foods {
			if food.Equal(head) {
				ateFood[id] = struct{}{}
				foodsToRemove[food] = struct{}{}
				break
			}
		}
	}

	// Remove eaten food
	if len(foodsToRemove) > 0 {
		newFoods := make([]Coord, 0, len(g.Foods))
		for _, food := range g.Foods {
			if _, ok := foodsToRemove[food]; !ok {
				newFoods = append(newFoods, food)
			}
		}
		g.Foods = newFoods
	}

	// Move snakes
	for id, snake := range g.Snakes {
		_, ok := ateFood[id]
		snake.Move(nextHeads[id], ok)
	}

	deadSnakes := make(map[int32]struct{})

	// Make grid empty
	for y := range g.grid {
		for x := range g.grid[y] {
			g.grid[y][x] = Cell{Type: CellEmpty}
		}
	}

	// Fill grid with snakes body
	for id, snake := range g.Snakes {
		for i := 1; i < len(snake.Points); i++ { // Skipping head
			p := snake.Points[i]
			g.grid[p.Y][p.X] = Cell{Type: CellSnake, PlayerID: id}
		}
	}

	// Found dead snakes
	for id, snake := range g.Snakes {
		head := snake.Points[0]

		// Head to head (no one gets score, all die)
		if idsInCell := headsMap[head]; len(idsInCell) > 1 {
			deadSnakes[id] = struct{}{}
			continue
		}

		// Kill; killer gets score
		cell := g.grid[head.Y][head.X]
		if cell.Type == CellSnake {
			deadSnakes[id] = struct{}{}

			killerID := cell.PlayerID
			if killerID != id {
				if p, ok := g.Players[killerID]; ok {
					p.Score++
				}
			}
		}
	}

	deadIDs = make([]int32, 0, len(deadSnakes))

	// Kill snakes
	for id := range deadSnakes {
		snake := g.Snakes[id]

		for _, p := range snake.Points {
			if rand.Float32() < 0.5 {
				isFood := false
				for _, food := range g.Foods {
					if food == p {
						isFood = true
						break
					}
				}

				if !isFood {
					g.Foods = append(g.Foods, p)
				}
			}
		}

		delete(g.Snakes, id)
		deadIDs = append(deadIDs, id) // TODO player role to viewer?
	}

	g.SpawnFood()
	g.RebuildGrid()

	return deadIDs
}

func (g *Game) toroid(c Coord) Coord {
	res := c.Copy()
	if res.X < 0 {
		res.X = res.X + g.Config.Width
	} else if res.X >= g.Config.Width {
		res.X = res.X - g.Config.Width
	}
	if res.Y < 0 {
		res.Y = res.Y + g.Config.Height
	} else if res.Y >= g.Config.Height {
		res.Y = res.Y - g.Config.Height
	}
	return res
}

func (g *Game) SpawnFood() {
	targetFood := int(g.Config.FoodStatic) + len(g.Snakes)

	needed := targetFood - len(g.Foods)
	if needed <= 0 {
		return
	}

	w := int(g.Config.Width)
	h := int(g.Config.Height)
	totalCells := w * h

	for i := 0; i < needed; i++ {
		startIdx := rand.Intn(totalCells)
		currentIdx := startIdx
		placed := false

		for {
			y := int32(currentIdx / w)
			x := int32(currentIdx % w)

			if g.grid[y][x].Type == CellEmpty {
				c := Coord{X: x, Y: y}
				g.Foods = append(g.Foods, c)
				g.grid[y][x] = Cell{Type: CellFood}
				placed = true
				break
			}

			currentIdx++

			if currentIdx >= totalCells {
				currentIdx = 0
			}

			if currentIdx == startIdx {
				break
			}
		}

		if !placed {
			return
		}
	}
}

func (g *Game) EnsureGrid() {
	if len(g.grid) == int(g.Config.Height) && len(g.grid[0]) == int(g.Config.Width) {
		return
	}

	g.grid = make([][]Cell, g.Config.Height)
	for y := range g.grid {
		g.grid[y] = make([]Cell, g.Config.Width)
	}

	g.RebuildGrid()
}

func (g *Game) RebuildGrid() {
	if len(g.grid) != int(g.Config.Height) {
		g.grid = make([][]Cell, g.Config.Height)
		for y := range g.grid {
			g.grid[y] = make([]Cell, g.Config.Width)
		}
	}

	for y := range g.grid {
		for x := range g.grid[y] {
			g.grid[y][x] = Cell{Type: CellEmpty}
		}
	}

	for _, food := range g.Foods {
		g.grid[food.Y][food.X] = Cell{Type: CellFood}
	}

	for id, snake := range g.Snakes {
		for _, p := range snake.Points {
			g.grid[p.Y][p.X] = Cell{Type: CellSnake, PlayerID: id}
		}
	}
}

func (g *Game) getCell(c Coord) (Cell, bool) {
	if c.X < 0 || c.X >= g.Config.Width ||
		c.Y < 0 || c.Y >= g.Config.Height {
		return Cell{}, false
	}
	return g.grid[c.Y][c.X], true
}

func (g *Game) SetCell(c Coord, cell Cell) {
	if c.X < 0 || c.X >= g.Config.Width ||
		c.Y < 0 || c.Y >= g.Config.Height {
		return
	}
	g.grid[c.Y][c.X] = cell
}

func (g *Game) DeepCopy() *Game {
	snakes := make(map[int32]*Snake)
	for id, s := range g.Snakes {
		points := make([]Coord, len(s.Points))
		copy(points, s.Points)

		snakes[id] = &Snake{
			State:         s.State,
			PlayerId:      s.PlayerId,
			Points:        points,
			HeadDirection: s.HeadDirection,
			NextDirection: s.NextDirection,
		}
	}

	foods := make([]Coord, len(g.Foods))
	copy(foods, g.Foods)

	players := make(map[int32]*Player)
	for id, p := range g.Players {
		player := &Player{
			Name:  p.Name,
			ID:    p.ID,
			Role:  p.Role,
			Type:  p.Type,
			Score: p.Score,
			Addr:  p.Addr,
		}

		players[id] = player
	}

	grid := make([][]Cell, g.Config.Height)
	for y := range g.grid {
		grid[y] = make([]Cell, g.Config.Width)
	}

	return &Game{
		Config:     g.Config,
		Name:       g.Name,
		CanJoin:    g.CanJoin,
		StateOrder: g.StateOrder,
		Snakes:     snakes,
		Foods:      foods,
		Players:    players,
		grid:       grid,
	}
}
