package main

import (
	"image/color"
	"log"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Цвета из макета.
var (
	bgColor     = color.NRGBA{R: 0x1a, G: 0x22, B: 0x26, A: 0xff}
	accentColor = color.NRGBA{R: 0xe0, G: 0x3a, B: 0x5a, A: 0xff} // красный круг
	titleColor  = color.NRGBA{R: 0x57, G: 0xe3, B: 0x9a, A: 0xff} // зелёный текст
	iconColor   = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
)

func main() {
	bp, err := newBeeper()
	if err != nil {
		log.Fatalf("не удалось инициализировать аудио: %v", err)
	}
	defer bp.close()

	a := app.New()
	a.Settings().SetTheme(darkTheme{theme.DefaultTheme()})
	w := a.NewWindow("Ominous Beeping App")

	btn := newBeepButton(func(running bool) {
		if running {
			bp.start()
		} else {
			bp.stop()
		}
	})

	// На каждый "пик" — визуальная пульсация кнопки.
	go func() {
		for range bp.beeped {
			fyne.Do(btn.pulse)
		}
	}()

	content := container.NewBorder(
		nil,
		container.NewPadded(makeTitle()),
		nil, nil,
		container.NewCenter(btn),
	)

	bg := canvas.NewRectangle(bgColor)
	w.SetContent(container.NewStack(bg, content))
	w.Resize(fyne.NewSize(320, 520))
	w.SetFixedSize(true)
	w.ShowAndRun()
}

// darkTheme форсирует тёмный вариант темы (светлые иконки на тёмном фоне)
// независимо от системных настроек ОС.
type darkTheme struct{ fyne.Theme }

func (darkTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	return theme.DefaultTheme().Color(n, theme.VariantDark)
}

// makeTitle собирает трёхстрочный заголовок (canvas.Text не умеет \n,
// поэтому каждая строка — отдельный объект).
func makeTitle() fyne.CanvasObject {
	line := func(s string) *canvas.Text {
		t := canvas.NewText(s, titleColor)
		t.TextStyle = fyne.TextStyle{Bold: true}
		t.TextSize = 30
		t.Alignment = fyne.TextAlignCenter
		return t
	}
	return container.NewVBox(line("OMINOUS"), line("BEEPING"), line("APP"))
}

// beepButton — круглая кнопка play/stop из макета с пульсацией.
type beepButton struct {
	widget.BaseWidget
	running  bool
	onToggle func(running bool)

	ring  *canvas.Circle
	inner *canvas.Circle
	icon  *canvas.Image

	size      fyne.Size
	pulse01   float64 // 0 = покой, 1 = пик пульсации
	pulseAnim *fyne.Animation
}

func newBeepButton(onToggle func(running bool)) *beepButton {
	b := &beepButton{onToggle: onToggle}

	b.ring = canvas.NewCircle(color.Transparent)
	b.ring.StrokeColor = accentColor
	b.ring.StrokeWidth = 12

	b.inner = canvas.NewCircle(accentColor)

	b.icon = canvas.NewImageFromResource(theme.MediaPlayIcon())
	b.icon.FillMode = canvas.ImageFillContain
	b.updateIcon()

	b.ExtendBaseWidget(b)
	return b
}

func (b *beepButton) updateIcon() {
	if b.running {
		b.icon.Resource = theme.MediaStopIcon()
	} else {
		b.icon.Resource = theme.MediaPlayIcon()
	}
	canvas.Refresh(b.icon)
}

func (b *beepButton) Tapped(_ *fyne.PointEvent) {
	b.running = !b.running
	b.updateIcon()
	if b.onToggle != nil {
		b.onToggle(b.running)
	}
}

// pulse запускает короткую анимацию «вспышки» кнопки.
func (b *beepButton) pulse() {
	if b.pulseAnim != nil {
		b.pulseAnim.Stop()
	}
	b.pulseAnim = fyne.NewAnimation(150*time.Millisecond, func(f float32) {
		// Резко вспыхнуть и плавно угаснуть.
		b.pulse01 = float64(1 - f)
		b.applyGeometry()
	})
	b.pulseAnim.Curve = fyne.AnimationEaseOut
	b.pulseAnim.Start()
}

func (b *beepButton) MinSize() fyne.Size { return fyne.NewSize(200, 200) }

// applyGeometry пересчитывает размеры/положение с учётом текущей пульсации.
func (b *beepButton) applyGeometry() {
	size := b.size
	if size.IsZero() {
		return
	}
	d := size.Width
	if size.Height < d {
		d = size.Height
	}
	cx, cy := size.Width/2, size.Height/2
	p := float32(b.pulse01)

	// Кольцо чуть раздувается и утолщается на пике.
	rd := d * (1 + 0.04*p)
	b.ring.StrokeWidth = 12 + 8*p
	b.ring.Resize(fyne.NewSize(rd, rd))
	b.ring.Move(fyne.NewPos(cx-rd/2, cy-rd/2))

	// Внутренний круг пульсирует заметнее.
	id := d * 0.60 * (1 + 0.14*p)
	b.inner.Resize(fyne.NewSize(id, id))
	b.inner.Move(fyne.NewPos(cx-id/2, cy-id/2))

	is := d * 0.22
	b.icon.Resize(fyne.NewSize(is, is))
	b.icon.Move(fyne.NewPos(cx-is/2, cy-is/2))

	canvas.Refresh(b.ring)
	canvas.Refresh(b.inner)
	canvas.Refresh(b.icon)
}

func (b *beepButton) CreateRenderer() fyne.WidgetRenderer {
	return &beepButtonRenderer{btn: b}
}

type beepButtonRenderer struct {
	btn *beepButton
}

func (r *beepButtonRenderer) Layout(size fyne.Size) {
	r.btn.size = size
	r.btn.applyGeometry()
}

func (r *beepButtonRenderer) MinSize() fyne.Size { return r.btn.MinSize() }
func (r *beepButtonRenderer) Refresh()           { r.btn.applyGeometry() }
func (r *beepButtonRenderer) Destroy()           {}

func (r *beepButtonRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.btn.ring, r.btn.inner, r.btn.icon}
}
