package gui

import (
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

	content      *fyne.Container
	gameScreen   *canvas.Image
	settingsForm *fyne.Container

	leaderboardData []Player
	lastState       GameState
	events          Events

	nameEntry     *widget.Entry
	gameNameEntry *widget.Entry
	widthEntry    *widget.Entry
	heightEntry   *widget.Entry
	foodEntry     *widget.Entry
	delayEntry    *widget.Entry
}

func NewGameWindow(name string, config domain.GameConfig) *GameWindow {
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

	gw.createSettingsForm(name, config)

	gw.content = container.NewStack(gw.settingsForm)

	sidebar := gw.createSidebar()

	content := container.NewBorder(nil, nil, nil, sidebar, gw.content)
	w.SetContent(content)

	return gw
}

func (gw *GameWindow) Run() {
	gw.Window.ShowAndRun()
}

func (gw *GameWindow) SetOnNewGame(f func(config domain.GameConfig, playerName, gameName string)) {
	gw.events.OnNewGame = f
}

func (gw *GameWindow) SetOnExit(f func()) {
	gw.events.OnExit = f
}

func (gw *GameWindow) SetOnJoinGame(f func(gameKey, myName string)) {
	gw.events.OnJoinGame = f
}

func (gw *GameWindow) SetOnChangeDir(f func(d domain.Direction)) {
	gw.events.OnChangeDir = f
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

func makeFixedCell(obj fyne.CanvasObject, w, h float32) fyne.CanvasObject {
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(w, h)), obj)
}
