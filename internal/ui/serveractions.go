package ui

import (
	"errors"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/i18n"
	"github.com/matheusmota/aish/internal/vault"
)

// serverActions holds the right-click menu and delete-confirmation state.
type serverActions struct {
	menuFor    *config.ServerEntry
	confirmFor *config.ServerEntry

	editBtn    widget.Clickable
	deleteBtn  widget.Clickable
	closeMenu  widget.Clickable
	confirmBtn widget.Clickable
	cancelBtn  widget.Clickable
	backdrop   widget.Clickable
}

func (s *serverActions) openMenu(srv config.ServerEntry) {
	cp := srv
	s.menuFor = &cp
}

func (s *serverActions) askDelete(srv config.ServerEntry) {
	cp := srv
	s.menuFor = nil
	s.confirmFor = &cp
}

func (s *serverActions) active() bool { return s.menuFor != nil || s.confirmFor != nil }

// deleteServer removes the catalog entry and its vault credential (a missing credential is tolerated).
func deleteServer(catalog *config.CatalogStore, v vault.Vault, id string) error {
	removed, err := catalog.DeleteServer(id)
	if err != nil {
		return err
	}
	if removed.CredentialRef != "" {
		if err := v.Delete(removed.CredentialRef); err != nil && !errors.Is(err, vault.ErrSecretNotFound) {
			return err
		}
	}
	return nil
}

func (a *App) layoutServerActions(gtx layout.Context) {
	s := &a.ctx
	if s.menuFor != nil {
		srv := *s.menuFor
		switch {
		case s.editBtn.Clicked(gtx):
			s.menuFor = nil
			a.serverModal.OpenEdit(srv)
			return
		case s.deleteBtn.Clicked(gtx):
			s.askDelete(srv)
			return
		case s.closeMenu.Clicked(gtx):
			s.menuFor = nil
			return
		}
		a.drawActionCard(gtx, srv.Name, []actionBtn{
			{&s.editBtn, i18n.T("menu.edit"), colAccentBlue},
			{&s.deleteBtn, i18n.T("menu.delete"), colDanger},
			{&s.closeMenu, i18n.T("delete.cancel"), colBorder},
		}, "")
		return
	}
	if s.confirmFor != nil {
		srv := *s.confirmFor
		switch {
		case s.confirmBtn.Clicked(gtx):
			_ = deleteServer(a.catalog, a.vault, srv.ID)
			delete(a.serverRows, srv.ID)
			s.confirmFor = nil
			return
		case s.cancelBtn.Clicked(gtx):
			s.confirmFor = nil
			return
		}
		a.drawActionCard(gtx, i18n.T("delete.title"), []actionBtn{
			{&s.confirmBtn, i18n.T("delete.confirm"), colDanger},
			{&s.cancelBtn, i18n.T("delete.cancel"), colBorder},
		}, i18n.T("delete.body", srv.Name))
	}
}

type actionBtn struct {
	btn   *widget.Clickable
	label string
	color color.NRGBA
}

func (a *App) drawActionCard(gtx layout.Context, title string, btns []actionBtn, body string) {
	max := gtx.Constraints.Max
	fillRect(gtx.Ops, image.Rectangle{Max: max}, colBgBackdrop)
	a.ctx.backdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: max}
	})
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := gtx.Dp(unit.Dp(360))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		macro := op.Record(gtx.Ops)
		dims := layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			kids := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(15), colTextPrimary, title, 2)
					})
				}),
			}
			if body != "" {
				kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(12), colTextMuted, body, 4)
					})
				}))
			}
			var row []layout.FlexChild
			for _, b := range btns {
				b := b
				row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return drawFlatButton(gtx, a.fonts, b.btn, b.label, unit.Sp(12), colBgInput, colBgHover, colTextPrimary, b.color, unit.Dp(12), unit.Dp(6))
					})
				}))
			}
			kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, row...)
			}))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		})
		call := macro.Stop()
		box := image.Rectangle{Max: dims.Size}
		drawBox(gtx, box, colBgSidebar, colBorder)
		call.Add(gtx.Ops)
		return dims
	})
}
