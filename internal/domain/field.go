package domain

import "math/rand"

type GameConfig struct {
	Width, Height int32
	FoodStatic    int32
	StateDelayMs  int32
}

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

type Field struct {
	Config GameConfig
	Snakes map[int32]*Snake
	Foods  []Coord
	grid   [][]Cell
}

func NewField(config GameConfig) *Field {
	f := &Field{
		Config: config,
		Snakes: make(map[int32]*Snake),
		Foods:  make([]Coord, 0, config.FoodStatic+1),
		grid:   make([][]Cell, config.Height),
	}
	for y := range f.grid {
		f.grid[y] = make([]Cell, config.Width)
	}

	return f
}

func (f *Field) Update(players map[int32]*Player) (deadIDs []int32) {
	headsMap := make(map[Coord][]int32)

	ateFood := make(map[int32]bool)
	foodsToRemove := make(map[Coord]bool)

	nextHeads := make(map[int32]Coord)
	for id, snake := range f.Snakes {

		head := snake.GetNextHead()
		head = f.toroid(head)
		nextHeads[id] = head

		headsMap[head] = append(headsMap[head], id)

		for _, food := range f.Foods {
			if food == head {
				ateFood[id] = true
				foodsToRemove[food] = true
				if p, ok := players[id]; ok {
					p.Score++
				}
				break
			}
		}
	}

	if len(foodsToRemove) > 0 {
		newFoods := make([]Coord, 0, len(f.Foods))
		for _, food := range f.Foods {
			if !foodsToRemove[food] {
				newFoods = append(newFoods, food)
			}
		}
		f.Foods = newFoods
	}

	for id, snake := range f.Snakes {
		snake.Move(nextHeads[id], ateFood[id])
	}

	deadSnakes := make(map[int32]bool)

	for y := range f.grid {
		for x := range f.grid[y] {
			f.grid[y][x] = Cell{Type: CellEmpty}
		}
	}

	for id, snake := range f.Snakes {
		for i := 1; i < len(snake.Points); i++ { // skipping head
			p := snake.Points[i]
			f.SetCell(p, Cell{Type: CellSnake, PlayerID: id})
		}
	}

	for id, snake := range f.Snakes {
		head := snake.Points[0]

		if idsInCell := headsMap[head]; len(idsInCell) > 1 {
			deadSnakes[id] = true
			continue
		}

		cell := f.GetCell(head)
		if cell.Type == CellSnake {
			deadSnakes[id] = true

			killerID := cell.PlayerID

			if killerID != id {
				if p, ok := players[killerID]; ok {
					p.Score++
				}
			}
		}
	}

	deadIDs = make([]int32, 0)

	for id := range deadSnakes {
		snake := f.Snakes[id]

		for _, p := range snake.Points {
			if rand.Float32() < 0.5 {
				isFoodAlready := false
				for _, f := range f.Foods {
					if f == p {
						isFoodAlready = true
						break
					}
				}

				if !isFoodAlready {
					f.Foods = append(f.Foods, p)
				}
			}
		}
		delete(f.Snakes, id)
		deadIDs = append(deadIDs, id)
		// players[id].Role = RoleViewer
	}

	f.SpawnFood()

	f.RebuildGrid()

	return deadIDs
}

func (field *Field) toroid(c Coord) Coord {
	res := c.Copy()
	if res.X < 0 {
		res.X = res.X + field.Config.Width
	} else if res.X >= field.Config.Width {
		res.X = res.X - field.Config.Width
	}
	if res.Y < 0 {
		res.Y = res.Y + field.Config.Height
	} else if res.Y >= field.Config.Height {
		res.Y = res.Y - field.Config.Height
	}
	return res
}

func (field *Field) SpawnFood() {
	targetFood := int(field.Config.FoodStatic) + len(field.Snakes)

	needed := targetFood - len(field.Foods)
	if needed <= 0 {
		return
	}

	w := int(field.Config.Width)
	h := int(field.Config.Height)
	totalCells := w * h

	for i := 0; i < needed; i++ {
		startIdx := rand.Intn(totalCells)
		currentIdx := startIdx
		placed := false

		for {
			y := int32(currentIdx / w)
			x := int32(currentIdx % w)

			if field.grid[y][x].Type == CellEmpty {
				c := Coord{X: x, Y: y}
				field.Foods = append(field.Foods, c)
				field.SetCell(c, Cell{Type: CellFood})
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

func (field *Field) removeFoodAt(c Coord) {
	for i, food := range field.Foods {
		if food.Equal(c) {
			field.Foods = append(field.Foods[:i], field.Foods[i+1:]...)
			return
		}
	}
}

func (field *Field) SetCell(c Coord, cell Cell) {
	if c.X < 0 || c.X >= field.Config.Width ||
		c.Y < 0 || c.Y >= field.Config.Height {
		return
	}
	field.grid[c.Y][c.X] = cell
}

func (field *Field) GetCell(c Coord) Cell {
	if c.X < 0 || c.X >= field.Config.Width ||
		c.Y < 0 || c.Y >= field.Config.Height {
		return Cell{Type: CellEmpty}
	}
	return field.grid[c.Y][c.X]
}

func (field *Field) RebuildGrid() {
	for y := range field.grid {
		for x := range field.grid[y] {
			field.grid[y][x] = Cell{Type: CellEmpty}
		}
	}

	for _, food := range field.Foods {
		field.SetCell(food, Cell{Type: CellFood})
	}

	for id, snake := range field.Snakes {
		for _, p := range snake.Points {
			field.SetCell(p, Cell{Type: CellSnake, PlayerID: id})
		}
	}
}
