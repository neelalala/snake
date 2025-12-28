package gui

import "github.com/neelalala/snake/internal/domain"

type UIGame struct {
	Key        string
	MasterName string
	Ip         string
	Players    int
	Size       string // "40x30"
	CanJoin    bool
}

type UIConfig struct {
	MasterName string
	Size       string
	Food       string
}

type Events struct {
	OnNewGame   func()
	OnExit      func()
	OnJoinGame  func(gameKey string)
	OnChangeDir func(d domain.Direction)
}

type Point struct {
	X, Y int
}

type SnakeData struct {
	Body []Point
	IsMe bool
}

type Player struct {
	Name     string
	Score    int
	IsMe     bool
	IsMaster bool
}

type GameState struct {
	Width   int
	Height  int
	Snakes  []SnakeData
	Food    []Point
	Players []Player
}
