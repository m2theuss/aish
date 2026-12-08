package ui

import (
	"image"
	"os/exec"
	"runtime"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/matheusmota/aish/internal/i18n"
)

// Version is shown in the About dialog; the main package sets it at startup.
var Version = "dev"

// ProjectURL is the project page opened from the About dialog.
const ProjectURL = "https://github.com/m2theuss/aish"

type aboutDialog struct {
	Visible  bool
	closeBtn widget.Clickable
	linkBtn  widget.Clickable
	backdrop widget.Clickable
}

// openURL opens a link in the default browser of the platform.
func openURL(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

func (a *App) layoutAbout(gtx layout.Context) {
	d := &a.about
	if d.closeBtn.Clicked(gtx) || d.backdrop.Clicked(gtx) {
		d.Visible = false
		return
	}
	if d.linkBtn.Clicked(gtx) {
		_ = openURL(ProjectURL)
	}
	max := gtx.Constraints.Max
	fillRect(gtx.Ops, image.Rectangle{Max: max}, colBgBackdrop)
	d.backdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: max} })
	gtx.Constraints.Min = max
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := gtx.Dp(unit.Dp(380))
		gtx.Constraints.Min = image.Point{X: w}
		gtx.Constraints.Max.X = w
		macro := op.Record(gtx.Ops)
		dims := layout.UniformInset(unit.Dp(24)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			center := func(w layout.Widget, bottom unit.Dp) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: bottom}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Center.Layout(gtx, w)
					})
				})
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				center(func(gtx layout.Context) layout.Dimensions {
					if !a.hasLogo {
						return layout.Dimensions{}
					}
					sz := gtx.Dp(unit.Dp(112))
					gtx.Constraints = layout.Exact(image.Pt(sz, sz))
					return widget.Image{Src: a.logoOp, Fit: widget.Contain}.Layout(gtx)
				}, unit.Dp(16)),
				center(func(gtx layout.Context) layout.Dimensions {
					return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(18), colTextPrimary, "aish", 1)
				}, unit.Dp(6)),
				center(func(gtx layout.Context) layout.Dimensions {
					return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(13), colTextMuted, Version, 1)
				}, unit.Dp(10)),
				center(func(gtx layout.Context) layout.Dimensions {
					return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(13), colTextMuted, i18n.T("about.desc"), 3)
				}, unit.Dp(12)),
				center(func(gtx layout.Context) layout.Dimensions {
					return clickable(gtx, &d.linkBtn, func(gtx layout.Context) layout.Dimensions {
						dd := drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(13), colAccentBlue, i18n.T("about.website"), 1)
						st := clip.Rect(image.Rect(0, dd.Size.Y-1, dd.Size.X, dd.Size.Y)).Push(gtx.Ops)
						fillRect(gtx.Ops, image.Rect(0, dd.Size.Y-1, dd.Size.X, dd.Size.Y), colAccentBlue)
						st.Pop()
						return dd
					})
				}, unit.Dp(20)),
				center(func(gtx layout.Context) layout.Dimensions {
					return drawFlatButton(gtx, a.fonts, &d.closeBtn, i18n.T("about.close"), unit.Sp(13), colBgInput, colBgHover, colTextPrimary, colBorder, unit.Dp(20), unit.Dp(7))
				}, 0),
			)
		})
		call := macro.Stop()
		box := image.Rectangle{Max: dims.Size}
		drawBox(gtx, box, colBgSidebar, colBorder)
		call.Add(gtx.Ops)
		return dims
	})
}
