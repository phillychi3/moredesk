package view

import "github.com/egoist/mygo/ui"

const (
	titleBarHeight = 26
	frameWidth     = 3
)

var (
	captionFrom, captionTo         = ui.Hex("#000080"), ui.Hex("#1084d0")
	captionIdleFrom, captionIdleTo = ui.Hex("#6f6b7d"), ui.Hex("#b3afbd")
	captionIdleText                = ui.Hex("#ebe8f0")
	captionButtonW, captionButtonH = float32(22), float32(20)
)

type glyph func(p *ui.Painter, x, y float32)

func fillInk(p *ui.Painter, x, y, w, h float32) {
	p.Fill(ui.Rect{X: x, Y: y, W: w, H: h}, ink, 0)
}

func miniWindow(p *ui.Painter, x, y, w, h float32) {
	fillInk(p, x, y, w, 2)
	fillInk(p, x, y, 1, h)
	fillInk(p, x+w-1, y, 1, h)
	fillInk(p, x, y+h-1, w, 1)
}

func minimizeGlyph(p *ui.Painter, x, y float32) { fillInk(p, x+1, y+7, 6, 2) }

func maximizeGlyph(p *ui.Painter, x, y float32) { miniWindow(p, x, y, 10, 9) }

func restoreGlyph(p *ui.Painter, x, y float32) {
	miniWindow(p, x+3, y, 7, 6)
	p.Fill(ui.Rect{X: x + 1, Y: y + 3, W: 7, H: 6}, face, 0)
	miniWindow(p, x+1, y+3, 7, 6)
}

func closeGlyph(p *ui.Painter, x, y float32) {
	for i := range 8 {
		d := float32(i)
		fillInk(p, x+d, y+d, 2, 1)
		fillInk(p, x+7-d, y+d, 2, 1)
	}
}

func captionButton(c *ui.Context, label string, draw glyph) ui.Element {
	b := ui.ButtonBase(c.Key("caption:" + label)).Label(label).KeepFocus().TabStop(false)
	pressed := b.Pressed()
	bevel(b, pressed).Background(face).Size(captionButtonW, captionButtonH).Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X+(r.W-10)/2, r.Y+5
		if pressed {
			x, y = x+1, y+1
		}
		draw(p, x, y)
	})
	return b
}

func (a *App) titleBar(c *ui.Context) {
	from, to, text := captionFrom, captionTo, lightHi
	if !c.WindowActive() {
		from, to, text = captionIdleFrom, captionIdleTo, captionIdleText
	}
	ui.Row(c).Height(titleBarHeight).Shrink(0).Padding(0, 3, 0, 5).Gap(6).AlignItems(ui.Center).
		Gradient(from, to, 90).DragWindow().Children(func() {
		ui.Image(c, smallCanImage).Size(16, 16)
		ui.Text(c, "MoreDesk").SingleLine().TextColor(text).Grow(1)
		ui.Row(c).Children(func() {
			captionButton(c, "最小化", minimizeGlyph).OnClick(a.window.Minimize)
			label, draw := "最大化", glyph(maximizeGlyph)
			if a.window.IsMaximized() {
				label, draw = "還原", restoreGlyph
			}
			captionButton(c, label, draw).MaximizeButton().OnClick(a.window.ToggleMaximize)
			ui.Box(c).Width(2)
			captionButton(c, "關閉視窗", closeGlyph).OnClick(a.window.Close)
		})
	})
}

func (a *App) windowFrame(c *ui.Context, body func()) {
	f := ui.Column(c).Fill().Background(face)
	if !a.window.IsMaximized() {
		f.Padding(frameWidth).InsetShadow(1, 1, 0, 0, lightHi).InsetShadow(-1, -1, 0, 0, shade)
	}
	f.Children(func() {
		a.titleBar(c)
		body()
	})
}
