package gui

import (
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	"github.com/neelalala/snake/internal/domain"
	"image"
	"image/color"
	"image/draw"
	"sort"
)

const (
	colWidthNum  = 40
	colWidthSize = 70
	colWidthBtn  = 50
	rowHeight    = 36
)

type GameWindow struct {
	App    fyne.App
	Window fyne.Window

	leaderboardList *widget.List
	gameInfoLabel   *widget.Label
	gamesContainer  *fyne.Container

	gameScreen *canvas.Image

	leaderboardData []Player
	lastState       GameState
	events          Events
}

func NewGameWindow() *GameWindow {
	a := app.New()
	w := a.NewWindow("Snake Game (Network)")
	w.Resize(fyne.NewSize(1000, 600))

	gw := &GameWindow{
		App:             a,
		Window:          w,
		events:          Events{},
		leaderboardData: make([]Player, 0),
	}

	gw.setupKeyboard()

	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.Black}, image.Point{}, draw.Src)

	gw.gameScreen = canvas.NewImageFromImage(img)
	gw.gameScreen.FillMode = canvas.ImageFillContain
	gw.gameScreen.ScaleMode = canvas.ImageScalePixels

	gameAreaContainer := container.NewStack(
		canvas.NewRectangle(color.Black),
		gw.gameScreen,
	)

	sidebar := gw.createSidebar()

	content := container.NewBorder(nil, nil, nil, sidebar, gameAreaContainer)
	w.SetContent(content)

	return gw
}

func (gw *GameWindow) Run() {
	gw.Window.ShowAndRun()
}

func (gw *GameWindow) SetOnNewGame(f func()) {
	gw.events.OnNewGame = f
}

func (gw *GameWindow) SetOnExit(f func()) {
	gw.events.OnExit = f
}

func (gw *GameWindow) SetOnJoinGame(f func(gameKey string)) {
	gw.events.OnJoinGame = f
}

func (gw *GameWindow) SetOnChangeDir(f func(d domain.Direction)) {
	gw.events.OnChangeDir = f
}

func (gw *GameWindow) UpdateGameState(state GameState) {
	gw.lastState = state
	gw.UpdateLeaderboard(state.Players)

	newImage := gw.drawGameToImage(state)

	fyne.Do(func() {
		gw.gameScreen.Image = newImage
		gw.gameScreen.Refresh()
	})
}

func (gw *GameWindow) drawGameToImage(state GameState) image.Image {
	const cellSize = 20

	width := state.Width * cellSize
	height := state.Height * cellSize

	img := image.NewRGBA(image.Rect(0, 0, width, height))

	bgColor := color.RGBA{20, 20, 20, 255}
	foodColor := color.RGBA{255, 50, 50, 255}
	myColor := color.RGBA{50, 200, 50, 255}
	enemyColor := color.RGBA{100, 100, 200, 255}

	draw.Draw(img, img.Bounds(), &image.Uniform{bgColor}, image.Point{}, draw.Src)

	drawRect := func(x, y int, c color.Color) {
		rect := image.Rect(x*cellSize, y*cellSize, (x+1)*cellSize, (y+1)*cellSize)

		rect = rect.Inset(1)
		draw.Draw(img, rect, &image.Uniform{c}, image.Point{}, draw.Src)
	}

	for _, f := range state.Food {
		drawRect(f.X, f.Y, foodColor)
	}

	for _, snake := range state.Snakes {
		col := enemyColor
		if snake.IsMe {
			col = myColor
		}

		for _, p := range snake.Body {
			drawRect(p.X, p.Y, col)
		}
	}

	return img
}

func (gw *GameWindow) UpdateLeaderboard(players []Player) {
	sort.Slice(players, func(i, j int) bool {
		return players[i].Score > players[j].Score
	})

	fyne.Do(func() {
		gw.leaderboardData = players
		if gw.leaderboardList != nil {
			gw.leaderboardList.Refresh()
		}
	})
}

func (gw *GameWindow) UpdateGameInfo(cfg Config) {
	text := fmt.Sprintf("Ведущий: %s\nРазмер: %s\nЕда: %s",
		cfg.MasterName, cfg.Size, cfg.Food)

	fyne.Do(func() {
		gw.gameInfoLabel.SetText(text)
	})
}

func (gw *GameWindow) UpdateGamesList(games []Game) {
	fyne.Do(func() {
		gw.gamesContainer.RemoveAll()

		for _, g := range games {
			gw.addGameRow(g)
		}

		gw.gamesContainer.Refresh()
	})
}

func (gw *GameWindow) setupKeyboard() {
	gw.Window.Canvas().SetOnTypedKey(func(k *fyne.KeyEvent) {
		var dir domain.Direction
		handled := true

		switch k.Name {
		case fyne.KeyW, fyne.KeyUp:
			dir = domain.UP
		case fyne.KeyS, fyne.KeyDown:
			dir = domain.DOWN
		case fyne.KeyA, fyne.KeyLeft:
			dir = domain.LEFT
		case fyne.KeyD, fyne.KeyRight:
			dir = domain.RIGHT
		default:
			handled = false
		}

		if handled && gw.events.OnChangeDir != nil {
			gw.events.OnChangeDir(dir)
		}
	})
}

func (gw *GameWindow) createSidebar() fyne.CanvasObject {
	leaderboard := gw.createLeaderboardSection()
	gameInfo := gw.createGameInfoSection()

	buttons := container.NewGridWithColumns(2,
		widget.NewButton("Выход", func() {
			if gw.events.OnExit != nil {
				gw.events.OnExit()
			} else {
				gw.Window.Close()
			}
		}),
		widget.NewButton("Новая игра", func() {
			if gw.events.OnNewGame != nil {
				gw.events.OnNewGame()
			}
		}),
	)

	serverList := gw.createServerListSection()

	topSection := container.NewGridWithColumns(2, leaderboard, gameInfo)

	sidebar := container.NewVBox(
		topSection,
		layout.NewSpacer(),
		buttons,
		layout.NewSpacer(),
		widget.NewLabel("Список игр:"),
		serverList,
	)

	return container.NewPadded(
		container.New(layout.NewGridWrapLayout(fyne.NewSize(350, 600)), sidebar),
	)
}

func (gw *GameWindow) createLeaderboardSection() fyne.CanvasObject {
	gw.leaderboardList = widget.NewList(
		func() int {
			return len(gw.leaderboardData)
		},
		func() fyne.CanvasObject {
			return widget.NewLabel("Template Name")
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			if i >= len(gw.leaderboardData) {
				return
			}
			p := gw.leaderboardData[i]

			text := fmt.Sprintf("%d. %s  %d", i+1, p.Name, p.Score)
			if p.IsMaster {
				text += " ⭐"
			}
			if p.IsDeputy {
				text += " 🌟"
			}
			label := o.(*widget.Label)
			label.SetText(text)

			if p.IsMe {
				label.TextStyle = fyne.TextStyle{Bold: true}
			} else {
				label.TextStyle = fyne.TextStyle{}
			}
		},
	)

	listContainer := container.NewGridWrap(fyne.NewSize(160, 150), gw.leaderboardList)
	return widget.NewCard("Рейтинг", "", listContainer)
}

func (gw *GameWindow) createGameInfoSection() fyne.CanvasObject {
	gw.gameInfoLabel = widget.NewLabel("Нет активной игры")
	return widget.NewCard("Текущая игра", "", gw.gameInfoLabel)
}

func makeFixedCell(obj fyne.CanvasObject, w, h float32) fyne.CanvasObject {
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(w, h)), obj)
}

func (gw *GameWindow) createServerListSection() fyne.CanvasObject {
	rightHeader := container.NewHBox(
		makeFixedCell(widget.NewLabelWithStyle("#", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}), colWidthNum, rowHeight),
		makeFixedCell(widget.NewLabelWithStyle("Размер", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}), colWidthSize, rowHeight),
		makeFixedCell(widget.NewLabelWithStyle("Вход", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}), colWidthBtn, rowHeight),
	)

	headerLabel := widget.NewLabelWithStyle("Ведущий", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})

	headerContainer := container.NewBorder(nil, nil, nil, rightHeader, headerLabel)

	gw.gamesContainer = container.NewVBox()

	scroll := container.NewVScroll(gw.gamesContainer)
	scroll.SetMinSize(fyne.NewSize(150, 200))

	return container.NewBorder(headerContainer, nil, nil, nil, scroll)
}

func (gw *GameWindow) addGameRow(game Game) {
	joinBtn := widget.NewButton("➜", func() {
		if gw.events.OnJoinGame != nil {
			gw.events.OnJoinGame(game.Key)
		}
	})
	if !game.CanJoin {
		joinBtn.Disable()
	}

	rightPart := container.NewHBox(
		makeFixedCell(widget.NewLabelWithStyle(fmt.Sprintf("%d", game.Players), fyne.TextAlignCenter, fyne.TextStyle{}), colWidthNum, rowHeight),
		makeFixedCell(widget.NewLabelWithStyle(game.Size, fyne.TextAlignCenter, fyne.TextStyle{}), colWidthSize, rowHeight),
		makeFixedCell(joinBtn, colWidthBtn, rowHeight),
	)

	nameLabel := widget.NewLabelWithStyle(game.MasterName, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	nameLabel.Truncation = fyne.TextTruncateEllipsis

	ipLabel := widget.NewLabelWithStyle("["+game.Key+"]", fyne.TextAlignLeading, fyne.TextStyle{Italic: true, Monospace: true})
	ipLabel.Truncation = fyne.TextTruncateEllipsis

	mainPart := container.NewVBox(nameLabel, ipLabel)

	rowContainer := container.NewBorder(nil, nil, nil, rightPart, mainPart)

	gw.gamesContainer.Add(rowContainer)
	gw.gamesContainer.Add(widget.NewSeparator())
}
