package view

import (
	_ "embed"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/Cubic_11.ttf
var cubicTTF []byte

//go:embed assets/stars.png
var starsPNG []byte

//go:embed assets/can.png
var canPNG []byte

//go:embed assets/can-small.png
var smallCanPNG []byte

var (
	starsTile     = mustBitmap(starsPNG)
	canImage      = mustBitmap(canPNG)
	smallCanImage = mustBitmap(smallCanPNG)
)

func mustBitmap(data []byte) *ui.Bitmap {
	b, err := ui.DecodeBitmap(data)
	if err != nil {
		panic(err)
	}
	return b.Pixelated()
}

const pixelFont = "Cubic 11"

// 點陣字只有在 12 的倍數才會對齊像素，畫面只用這兩種大小。
const (
	textSize  = 12
	titleSize = 24
)

func LoadFonts() error { return ui.RegisterFont(cubicTTF, pixelFont) }

var (
	paper    = ui.Hex("#fffbe6")
	paperAlt = ui.Hex("#fff1c4")
	ink      = ui.Hex("#1a1230")
	inkMuted = ui.Hex("#5d5478")
	pink     = ui.Hex("#c2186f")
	pinkSoft = ui.Hex("#ffd3e8")
	linkBlue = ui.Hex("#0000cc")
	sky      = ui.Hex("#cfe6ff")
	face     = ui.Hex("#d6d2c8")
	lightHi  = ui.Hex("#ffffff")
	shade    = ui.Hex("#7d7888")
	lime     = ui.Hex("#5dff6e")
	yellow   = ui.Hex("#ffe640")
	black    = ui.Hex("#0b0716")
	danger   = ui.Hex("#b8001f")
	warning  = ui.Hex("#9a3b00")
	success  = ui.Hex("#0b6b2b")
)

var retroTheme = func() *ui.Theme {
	t := *ui.LightTheme()
	t.Background, t.Text, t.TextMuted = paper, ink, inkMuted
	t.Surface, t.SurfaceHover, t.SurfacePressed = face, ui.Hex("#e6e2d8"), ui.Hex("#c2beb4")
	t.Border = ink
	t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = pink, ui.Hex("#d92a82"), ui.Hex("#9c1058"), lightHi
	t.Danger, t.Warning, t.Success = danger, warning, success
	t.Inverse, t.InverseText = black, lime
	t.Focus = linkBlue
	t.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 8, ThumbWidth: 4, Square: true, Flush: true,
		Thumb: shade, Hover: pink, Active: pink,
	}
	t.Radius = 0
	t.Font, t.FontSize = pixelFont+", Microsoft JhengHei UI", textSize
	return &t
}()

func bevel(e ui.Element, sunken bool) ui.Element {
	hi, lo := lightHi, shade
	if sunken {
		hi, lo = lo, hi
	}
	return e.Border(1, ink).InsetShadow(2, 2, 0, 0, hi).InsetShadow(-2, -2, 0, 0, lo)
}

func button(c *ui.Context, label string, primary bool) ui.Element {
	b := ui.ButtonBase(c)
	bg, fg := face, ink
	if primary {
		bg, fg = pink, lightHi
	}
	if b.Hovered() && !primary {
		bg = pinkSoft
	}
	bevel(b, b.Pressed()).Background(bg).TextColor(fg).Padding(8, 14).Center().
		Children(func() { ui.Text(c, label).SingleLine() })
	return b
}

func link(c *ui.Context, label string) ui.Element {
	b := ui.ButtonBase(c)
	color := linkBlue
	if b.Hovered() {
		color = pink
	}
	return b.Padding(2, 0).TextColor(color).Children(func() { ui.Text(c, label).Underline().SingleLine() })
}

func panel(c *ui.Context, title string, body func()) ui.Element {
	return ui.Column(c).Background(paper).Border(2, ink).Children(func() {
		ui.Text(c, title).Padding(5, 8).Background(pink).TextColor(lightHi)
		body()
	})
}

func counter(c *ui.Context, label, value string) {
	ui.Column(c).Gap(4).AlignItems(ui.End).Children(func() {
		ui.Text(c, label).TextColor(yellow)
		ui.Row(c).Label(label+" "+value).Padding(2).Gap(1).Background(shade).Border(1, lightHi).Children(func() {
			for _, r := range value {
				ui.Text(c, string(r)).FontSize(titleSize).TextColor(lime).Background(black).
					MinWidth(18).Padding(1, 2).TextAlign(ui.Center).AccessHidden(true)
			}
		})
	})
}

func sticker(c *ui.Context, text string, bg, fg ui.Color) {
	bevel(ui.Box(c), false).Size(88, 31).Center().Background(bg).AccessHidden(true).
		Children(func() { ui.Text(c, text).TextColor(fg).SingleLine() })
}

// marquee 是跑馬燈。刻意一格一格跳：既是當年的樣子，也不必每秒重畫 60 次。
// 視窗不在前景或系統要求減少動態效果時停住。
func marquee(c *ui.Context, text string) {
	const step, every = 6, 120 * time.Millisecond
	width, _ := c.Size()
	length := float32(utf8.RuneCountInString(text) * textSize)
	var x float32
	if c.WindowActive() && !c.Preferences().ReduceMotion {
		ticks := c.Now().UnixMilli() / every.Milliseconds()
		x = width - float32((ticks*step)%int64(width+length))
		c.After(every)
	}
	ui.Row(c).Clip().Height(24).Background(black).BorderWidth(1, 0).BorderColor(lime).Children(func() {
		ui.Text(c, text).SingleLine().TextColor(lime).Width(length+24).Shrink(0).Translate(x, 0)
	})
}

func starfield(p *ui.Painter, r ui.Rect) {
	const tile = 128
	for y := r.Y; y < r.Y+r.H; y += tile {
		for x := r.X; x < r.X+r.W; x += tile {
			p.Image(starsTile, ui.Rect{X: x, Y: y, W: tile, H: tile}, ui.FillBox)
		}
	}
}
