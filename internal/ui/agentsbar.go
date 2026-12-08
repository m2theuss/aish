package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/matheusmota/aish/internal/i18n"
)

// actionBtnW is the shared minimum width of the Suspend, Resume and End buttons.
const actionBtnW = unit.Dp(78)

type agentChip struct {
	suspendBtn widget.Clickable
	resumeBtn  widget.Clickable
	endBtn     widget.Clickable
}

func (tu *tabUI) chip(id int) *agentChip {
	if tu.chips == nil {
		tu.chips = make(map[int]*agentChip)
	}
	c, ok := tu.chips[id]
	if !ok {
		c = &agentChip{}
		tu.chips[id] = c
	}
	return c
}

// layoutAgentsBar draws the agent sessions of the tab connection with Resume and End actions.
// It is hidden when the tab has no agent sessions.
func (a *App) layoutAgentsBar(gtx layout.Context, tu *tabUI, infos []AgentInfo) layout.Dimensions {
	if len(infos) == 0 {
		return layout.Dimensions{}
	}
	barW := gtx.Constraints.Max.X
	barH := gtx.Dp(unit.Dp(30))
	fillRect(gtx.Ops, image.Rect(0, 0, barW, barH), colBgMicroBar)
	fillRect(gtx.Ops, image.Rect(0, barH-1, barW, barH), colBorder)

	barGtx := gtx
	barGtx.Constraints = layout.Exact(image.Pt(barW, barH))
	kids := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(11), colTextMuted, i18n.T("agent.panel.title"), 1)
			})
		}),
	}
	for _, info := range infos {
		info := info
		chip := tu.chip(info.ID)
		state := i18n.T("agent.state.active")
		fg := colReadOnly
		if info.Suspended {
			state = i18n.T("agent.state.suspended")
			fg = colWriteMode
		}
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(11), fg, "@"+info.Name+" ("+state+")", 1)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !info.Suspended {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(actionBtnW)
							return drawFlatButton(gtx, a.fonts, &chip.resumeBtn, i18n.T("agent.resume"), unit.Sp(11), colReadOnlyBg, colBgHover, colReadOnly, colReadOnly, unit.Dp(7), unit.Dp(2))
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if info.Suspended {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(actionBtnW)
							return drawFlatButton(gtx, a.fonts, &chip.suspendBtn, i18n.T("agent.suspend"), unit.Sp(11), colBgInput, colBgHover, colTextPrimary, colTextDim, unit.Dp(7), unit.Dp(2))
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(actionBtnW)
						return drawFlatButton(gtx, a.fonts, &chip.endBtn, i18n.T("agent.end"), unit.Sp(11), colDangerBg, colDanger, colTextPrimary, colDanger, unit.Dp(7), unit.Dp(2))
					}),
				)
			})
		}))
	}
	layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(barGtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, kids...)
	})
	return layout.Dimensions{Size: image.Pt(barW, barH)}
}
