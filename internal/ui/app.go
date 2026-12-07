package ui

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/mcpbridge"
	"github.com/matheusmota/aish/internal/vault"
)

const doubleClickWindow = 400 * time.Millisecond

type serverRowUI struct {
	selectBtn     widget.Clickable
	editBtn       widget.Clickable
	delBtn        widget.Clickable
	rightClickTag struct{}
}

type tabUI struct {
	session      *TabSession
	selectBtn    widget.Clickable
	closeBtn     widget.Clickable
	safetyBtn    widget.Clickable
	stopAgentBtn widget.Clickable
	reconnectBtn widget.Clickable
	approveBtn   widget.Clickable
	denyBtn      widget.Clickable
	sudoPassEd   widget.Editor
	lastApproval *PendingApproval
	termView     TerminalView
}

// App owns the WindTerm-style minimalist dark desktop UI and all open TabSessions.
type App struct {
	win      *windowHandle
	fonts    Fonts
	logoOp   paint.ImageOp
	hasLogo  bool
	paths    config.AppPaths
	catalog  *config.CatalogStore
	profiles *config.ProfileRegistry
	vault    vault.Vault

	sidebarOpen      bool
	sidebarToggleBtn widget.Clickable
	addServerBtn     widget.Clickable
	filterEd         widget.Editor
	serverList       widget.List
	serverRows       map[string]*serverRowUI
	selectedServerID string
	lastClickID      string
	lastClickAt      time.Time

	tabs       []*tabUI
	activeTab  int
	tabCounter int

	serverModal ServerModal
	tofuModal   TOFUModal
}

// NewApp constructs a ready-to-run Gio desktop application instance.
func NewApp(paths config.AppPaths, catalog *config.CatalogStore, profiles *config.ProfileRegistry, v vault.Vault) *App {
	logoOp, hasLogo := LoadEmbeddedLogo()
	a := &App{
		fonts:       LoadEmbeddedFonts(),
		logoOp:      logoOp,
		hasLogo:     hasLogo,
		paths:       paths,
		catalog:     catalog,
		profiles:    profiles,
		vault:       v,
		sidebarOpen: true,
		serverRows:  make(map[string]*serverRowUI),
		activeTab:   -1,
		serverModal: newServerModal(),
	}
	a.filterEd.SingleLine = true
	a.serverList.Axis = layout.Vertical
	return a
}

// CloseAllTabs cleanly terminates all open sessions and deletes their ephemeral workspaces.
func (a *App) CloseAllTabs() {
	for _, t := range a.tabs {
		t.session.Close()
	}
	a.tabs = nil
	a.activeTab = -1
}

// OpenServerTab launches a new SSH tab session for srv and focuses its terminal.
func (a *App) OpenServerTab(srv config.ServerEntry) error {
	a.tabCounter++
	tabID := fmt.Sprintf("tab-%d", a.tabCounter)

	invalidate := func() {
		if a.win != nil {
			a.win.invalidate()
		}
	}
	sess, err := NewTabSession(tabID, srv, SessionDeps{
		Paths:      a.paths,
		Profiles:   a.profiles,
		Vault:      a.vault,
		Invalidate: invalidate,
	})
	if err != nil {
		return err
	}

	tu := &tabUI{session: sess}
	tu.sudoPassEd.SingleLine = true
	tu.sudoPassEd.Mask = '•'
	tu.termView.RequestFocus()

	a.tabs = append(a.tabs, tu)
	a.activeTab = len(a.tabs) - 1
	invalidate()
	return nil
}

func (a *App) closeTabAt(idx int) {
	if idx < 0 || idx >= len(a.tabs) {
		return
	}
	closing := a.tabs[idx]
	closing.session.Close()

	a.tabs = append(a.tabs[:idx], a.tabs[idx+1:]...)
	if len(a.tabs) == 0 {
		a.activeTab = -1
	} else if a.activeTab >= len(a.tabs) {
		a.activeTab = len(a.tabs) - 1
	} else if idx < a.activeTab {
		a.activeTab--
	}
}

// Layout renders the full WindTerm-style dark desktop workspace and active overlays.
func (a *App) Layout(gtx layout.Context) layout.Dimensions {
	full := gtx.Constraints.Max
	fillRect(gtx.Ops, image.Rectangle{Max: full}, colBgTerminal)

	var activeTOFU *PendingTOFU
	if a.activeTab >= 0 && a.activeTab < len(a.tabs) {
		_, _, _, _, activeTOFU, _ = a.tabs[a.activeTab].session.StatusSnapshot()
	}
	modalOpen := a.serverModal.Visible || activeTOFU != nil

	// Main workspace layout: Top Tab Bar + [Collapsible Sidebar | Active Session Area]
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.layoutTopTabBar(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !a.sidebarOpen {
						return layout.Dimensions{}
					}
					return a.layoutSidebar(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return a.layoutActiveTabWorkspace(gtx, !modalOpen)
				}),
			)
		}),
	)

	// Foreground modals (TOFU prompt or Add/Edit Server)
	if activeTOFU != nil {
		a.tofuModal.Layout(gtx, a.fonts, activeTOFU)
	} else if a.serverModal.Visible {
		a.serverModal.Layout(gtx, a.fonts, a.catalog, a.vault, func(saved config.ServerEntry) {
			a.selectedServerID = saved.ID
		})
	}

	return layout.Dimensions{Size: full}
}

func (a *App) layoutTopTabBar(gtx layout.Context) layout.Dimensions {
	if a.sidebarToggleBtn.Clicked(gtx) {
		a.sidebarOpen = !a.sidebarOpen
	}

	closeIdx := -1
	activateIdx := -1
	for i, t := range a.tabs {
		if t.closeBtn.Clicked(gtx) {
			closeIdx = i
		} else if t.selectBtn.Clicked(gtx) {
			activateIdx = i
		}
	}
	if activateIdx >= 0 {
		a.activeTab = activateIdx
		a.tabs[activateIdx].termView.RequestFocus()
	}
	if closeIdx >= 0 {
		a.closeTabAt(closeIdx)
	}

	barH := gtx.Dp(unit.Dp(36))
	barW := gtx.Constraints.Max.X
	fillRect(gtx.Ops, image.Rect(0, 0, barW, barH), colBgTabBar)
	fillRect(gtx.Ops, image.Rect(0, barH-1, barW, barH), colBorder)

	barGtx := gtx
	barGtx.Constraints = layout.Exact(image.Pt(barW, barH))

	var children []layout.FlexChild
	// Sidebar collapse/expand button centered vertically & horizontally inside the top bar
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		icon := ">>"
		if a.sidebarOpen {
			icon = "<<"
		}
		btnW := gtx.Dp(unit.Dp(34))
		btnH := barH - 1
		return layout.Inset{Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.sidebarToggleBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				bg := colBgTabIdle
				if a.sidebarToggleBtn.Hovered() {
					bg = colBgHover
				}
				box := image.Rect(0, 0, btnW, btnH)
				fillRect(gtx.Ops, box, bg)
				fillRect(gtx.Ops, image.Rect(btnW-1, 0, btnW, btnH), colBorder)
				btnGtx := gtx
				btnGtx.Constraints = layout.Exact(image.Pt(btnW, btnH))
				layout.Center.Layout(btnGtx, func(gtx layout.Context) layout.Dimensions {
					return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(11), colTextMuted, icon, 1)
				})
				return layout.Dimensions{Size: image.Pt(btnW, btnH)}
			})
		})
	}))

	// Open server tabs
	for i := range a.tabs {
		idx := i
		tu := a.tabs[idx]
		isActive := idx == a.activeTab
		srvColor := parseHexColor(tu.session.Server.Color)
		state, _, agentRunning, activeAgent, _, _ := tu.session.StatusSnapshot()

		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			bg := colBgTabIdle
			fg := colTextMuted
			if isActive {
				bg = colBgTabActive
				fg = colTextPrimary
			} else if tu.selectBtn.Hovered() {
				bg = colBgHover
			}

			tabTitle := tu.session.Server.Name
			if agentRunning && activeAgent != "" {
				tabTitle += " · @" + activeAgent
			} else if state == SessionConnecting {
				tabTitle += " …"
			} else if state == SessionDisconnected || state == SessionError {
				tabTitle += " !"
			}

			macro := op.Record(gtx.Ops)
			dims := layout.Inset{Left: unit.Dp(10), Right: unit.Dp(6), Top: unit.Dp(7), Bottom: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return tu.selectBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									sq := gtx.Dp(unit.Dp(9))
									fillRect(gtx.Ops, image.Rect(0, 0, sq, sq), srvColor)
									return layout.Dimensions{Size: image.Pt(sq+gtx.Dp(unit.Dp(7)), sq)}
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(12), fg, tabTitle, 1)
								}),
							)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							closeFg := colTextDim
							if tu.closeBtn.Hovered() {
								closeFg = colDanger
							}
							return tu.closeBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(13), closeFg, "×", 1)
								})
							})
						})
					}),
				)
			})
			call := macro.Stop()

			box := image.Rect(0, 0, dims.Size.X, barH-1)
			fillRect(gtx.Ops, box, bg)
			fillRect(gtx.Ops, image.Rect(box.Max.X-1, 0, box.Max.X, barH-1), colBorder)
			if isActive {
				fillRect(gtx.Ops, image.Rect(0, 0, box.Max.X, 2), srvColor)
			}
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(dims.Size.X, barH)}
		}))
	}

	layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(barGtx, children...)
	return layout.Dimensions{Size: image.Pt(barW, barH)}
}

func (a *App) layoutSidebar(gtx layout.Context) layout.Dimensions {
	if a.addServerBtn.Clicked(gtx) {
		defAgent := "claude"
		if a.profiles != nil && a.profiles.DefaultAgent != "" {
			defAgent = a.profiles.DefaultAgent
		}
		a.serverModal.OpenAdd(defAgent)
	}

	sideW := gtx.Dp(unit.Dp(252))
	sideH := gtx.Constraints.Max.Y
	box := image.Rect(0, 0, sideW, sideH)
	fillRect(gtx.Ops, box, colBgSidebar)
	fillRect(gtx.Ops, image.Rect(sideW-1, 0, sideW, sideH), colBorder)

	sideGtx := gtx
	sideGtx.Constraints = layout.Exact(image.Pt(sideW-1, sideH))

	servers := a.catalog.FilterServers(a.filterEd.Text())
	for _, srv := range servers {
		row := a.ensureRowUI(srv.ID)
		if row.editBtn.Clicked(sideGtx) {
			a.serverModal.OpenEdit(srv)
		}
		if row.delBtn.Clicked(sideGtx) {
			if removed, err := a.catalog.DeleteServer(srv.ID); err == nil {
				_ = a.vault.Delete(removed.CredentialRef)
			}
			delete(a.serverRows, srv.ID)
			servers = a.catalog.FilterServers(a.filterEd.Text())
			break
		}
		if row.selectBtn.Clicked(sideGtx) {
			now := time.Now()
			if a.lastClickID == srv.ID && now.Sub(a.lastClickAt) <= doubleClickWindow {
				a.lastClickID = ""
				_ = a.OpenServerTab(srv)
			} else {
				a.selectedServerID = srv.ID
				a.lastClickID = srv.ID
				a.lastClickAt = now
			}
		}
	}

	layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(sideGtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return drawTextInput(gtx, a.fonts, &a.filterEd, "Filtrar servidores...", unit.Sp(12))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return drawFlatButton(gtx, a.fonts, &a.addServerBtn, "+ Adicionar Servidor", unit.Sp(12), colAccentBlue, colBorderFocus, colTextPrimary, colAccentBlue, unit.Dp(10), unit.Dp(6))
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if len(servers) == 0 {
					msg := "Nenhum servidor salvo.\nClique em + Adicionar Servidor."
					if strings.TrimSpace(a.filterEd.Text()) != "" {
						msg = "Nenhum servidor corresponde ao filtro."
					}
					return layout.Inset{Top: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(12), colTextDim, msg, 3)
					})
				}

				return a.serverList.Layout(gtx, len(servers), func(gtx layout.Context, i int) layout.Dimensions {
					srv := servers[i]
					row := a.ensureRowUI(srv.ID)
					selected := a.selectedServerID == srv.ID
					srvCol := parseHexColor(srv.Color)

					return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						bg := colBgSidebar
						if selected || row.selectBtn.Hovered() {
							bg = colBgHover
						}

						macro := op.Record(gtx.Ops)
						dims := layout.Inset{Left: unit.Dp(8), Right: unit.Dp(6), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return row.selectBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												sq := gtx.Dp(unit.Dp(10))
												fillRect(gtx.Ops, image.Rect(0, 0, sq, sq), srvCol)
												return layout.Dimensions{Size: image.Pt(sq+gtx.Dp(unit.Dp(8)), sq)}
											}),
											layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
												sub := srv.Username + "@" + srv.Host
												if srv.Port != 22 {
													sub += ":" + strconv.Itoa(srv.Port)
												}
												return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
													layout.Rigid(func(gtx layout.Context) layout.Dimensions {
														return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(12), colTextPrimary, srv.Name, 1)
													}),
													layout.Rigid(func(gtx layout.Context) layout.Dimensions {
														return drawLabel(gtx, a.fonts, a.fonts.Mono, unit.Sp(10), colTextMuted, sub, 1)
													}),
												)
											}),
										)
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									edCol := colTextDim
									if row.editBtn.Hovered() {
										edCol = colTextPrimary
									}
									return row.editBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.Inset{Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(11), edCol, "Edit", 1)
										})
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									delCol := colTextDim
									if row.delBtn.Hovered() {
										delCol = colDanger
									}
									return row.delBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.Inset{Left: unit.Dp(4), Right: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(13), delCol, "×", 1)
										})
									})
								}),
							)
						})
						call := macro.Stop()

						r := image.Rectangle{Max: dims.Size}
						fillRect(gtx.Ops, r, bg)
						if selected {
							strokeRect(gtx.Ops, r, colBorder, 1)
						}
						call.Add(gtx.Ops)

						// Capture right-click on the server row to open Edit modal without interfering with left-click / double-click.
						rcArea := clip.Rect(r).Push(gtx.Ops)
						pass := pointer.PassOp{}.Push(gtx.Ops)
						event.Op(gtx.Ops, &row.rightClickTag)
						for {
							ev, ok := gtx.Event(pointer.Filter{
								Target: &row.rightClickTag,
								Kinds:  pointer.Press,
							})
							if !ok {
								break
							}
							if pe, isPtr := ev.(pointer.Event); isPtr && pe.Kind == pointer.Press && pe.Buttons.Contain(pointer.ButtonSecondary) {
								a.serverModal.OpenEdit(srv)
							}
						}
						pass.Pop()
						rcArea.Pop()

						return dims
					})
				})
			}),
		)
	})

	return layout.Dimensions{Size: image.Pt(sideW, sideH)}
}

func (a *App) layoutActiveTabWorkspace(gtx layout.Context, allowFocus bool) layout.Dimensions {
	if a.activeTab < 0 || a.activeTab >= len(a.tabs) {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !a.hasLogo {
						return layout.Dimensions{}
					}
					sz := gtx.Dp(unit.Dp(56))
					imgGtx := gtx
					imgGtx.Constraints = layout.Exact(image.Pt(sz, sz))
					return layout.Inset{Bottom: unit.Dp(12)}.Layout(imgGtx, func(gtx layout.Context) layout.Dimensions {
						return widget.Image{Src: a.logoOp, Fit: widget.Contain}.Layout(gtx)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					hint := "Duplo clique em um servidor na barra lateral para abrir uma sessão SSH.\nDentro do terminal, inicie uma linha com @ para acionar um agente CLI local."
					return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(13), colTextDim, hint, 3)
				}),
			)
		})
	}

	tu := a.tabs[a.activeTab]
	sess := tu.session
	state, errMsg, agentRunning, activeAgent, _, approval := sess.StatusSnapshot()

	if tu.safetyBtn.Clicked(gtx) {
		sess.Safety.SetWriteAllowed(!sess.Safety.IsWriteAllowed())
	}
	if tu.stopAgentBtn.Clicked(gtx) {
		sess.StopAgent()
	}
	if tu.reconnectBtn.Clicked(gtx) {
		sess.StartConnect()
		tu.termView.RequestFocus()
	}

	if approval != nil && tu.lastApproval != approval {
		tu.lastApproval = approval
		tu.sudoPassEd.SetText(approval.DefaultSudoSecret)
	} else if approval == nil && tu.lastApproval != nil {
		tu.lastApproval = nil
		tu.sudoPassEd.SetText("")
	}

	if approval != nil {
		if tu.approveBtn.Clicked(gtx) {
			sudoPw := tu.sudoPassEd.Text()
			tu.sudoPassEd.SetText("")
			approval.Resolve(true, sudoPw)
			tu.termView.Focus(gtx)
		} else if tu.denyBtn.Clicked(gtx) {
			tu.sudoPassEd.SetText("")
			approval.Resolve(false, "")
			tu.termView.Focus(gtx)
		}
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// 1. Session Control Micro-Bar
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.layoutSessionMicroBar(gtx, tu, agentRunning, activeAgent)
		}),
		// 2. Reconnect Bar on disconnect / error
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if state != SessionDisconnected && state != SessionError {
				return layout.Dimensions{}
			}
			return a.layoutReconnectBanner(gtx, tu, errMsg)
		}),
		// 3. Inline 1-Click MCP Approval Banner (never blocks UI thread!)
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if approval == nil {
				return layout.Dimensions{}
			}
			return a.layoutApprovalBanner(gtx, tu, approval)
		}),
		// 4. 60 FPS GPU Terminal Viewport
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			needSudoFocus := approval != nil && approval.Req.Kind == mcpbridge.ApprovalSudo && gtx.Focused(&tu.sudoPassEd)
			return tu.termView.Layout(gtx, a.fonts, sess, allowFocus && !needSudoFocus)
		}),
	)
}

func (a *App) layoutSessionMicroBar(gtx layout.Context, tu *tabUI, agentRunning bool, activeAgent string) layout.Dimensions {
	sess := tu.session
	barW := gtx.Constraints.Max.X
	barH := gtx.Dp(unit.Dp(30))
	fillRect(gtx.Ops, image.Rect(0, 0, barW, barH), colBgMicroBar)
	fillRect(gtx.Ops, image.Rect(0, barH-1, barW, barH), colBorder)

	target := fmt.Sprintf("%s@%s:%d", sess.Server.Username, sess.Server.Host, sess.Server.Port)
	pwd := sess.Engine.PWD()
	if pwd == "" {
		pwd = "~"
	}
	infoLine := target + "  ·  PWD: " + pwd

	writeMode := sess.Safety.IsWriteAllowed()
	modeLabel := "● Somente Leitura"
	modeFg := colReadOnly
	modeBg := colReadOnlyBg
	if writeMode {
		modeLabel = "● Escrita Liberada"
		modeFg = colWriteMode
		modeBg = colWriteModeBg
	}

	barGtx := gtx
	barGtx.Constraints = layout.Exact(image.Pt(barW, barH))

	layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(barGtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					mat := colorMaterial(gtx.Ops, colTextMuted)
					lbl := widget.Label{MaxLines: 1, Truncator: "..."}
					return lbl.Layout(gtx, a.fonts.Shaper, a.fonts.Mono, unit.Sp(11), infoLine, mat)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !agentRunning {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return drawFlatButton(gtx, a.fonts, &tu.stopAgentBtn, "Parar @"+activeAgent, unit.Sp(11), colDangerBg, colDanger, colTextPrimary, colDanger, unit.Dp(8), unit.Dp(3))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drawFlatButton(gtx, a.fonts, &tu.safetyBtn, modeLabel, unit.Sp(11), modeBg, colBgHover, modeFg, modeFg, unit.Dp(9), unit.Dp(3))
			}),
		)
	})

	return layout.Dimensions{Size: image.Pt(barW, barH)}
}

func (a *App) layoutReconnectBanner(gtx layout.Context, tu *tabUI, errMsg string) layout.Dimensions {
	if errMsg == "" {
		errMsg = "Conexão encerrada."
	}
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(12), colDanger, errMsg, 2)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return drawFlatButton(gtx, a.fonts, &tu.reconnectBtn, "Reconectar", unit.Sp(12), colAccentBlue, colBorderFocus, colTextPrimary, colAccentBlue, unit.Dp(10), unit.Dp(4))
				})
			}),
		)
	})
	call := macro.Stop()

	box := image.Rectangle{Max: dims.Size}
	fillRect(gtx.Ops, box, colBgBannerErr)
	fillRect(gtx.Ops, image.Rect(0, dims.Size.Y-1, dims.Size.X, dims.Size.Y), colDanger)
	call.Add(gtx.Ops)
	return dims
}

func (a *App) layoutApprovalBanner(gtx layout.Context, tu *tabUI, approval *PendingApproval) layout.Dimensions {
	isSudo := approval.Req.Kind == mcpbridge.ApprovalSudo
	title := "Confirmação MCP (Somente Leitura):"
	if isSudo {
		title = "Elevação SUDO solicitada pela IA:"
	}

	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(12), colWriteMode, title, 1)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return drawLabel(gtx, a.fonts, a.fonts.Mono, unit.Sp(12), colTextPrimary, approval.Req.Command, 2)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !isSudo {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(140))
					gtx.Constraints.Max.X = gtx.Dp(unit.Dp(160))
					return drawTextInput(gtx, a.fonts, &tu.sudoPassEd, "Senha sudo", unit.Sp(12))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(8), Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return drawFlatButton(gtx, a.fonts, &tu.approveBtn, "Permitir (1x)", unit.Sp(12), colReadOnlyBg, colBgHover, colReadOnly, colReadOnly, unit.Dp(10), unit.Dp(4))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drawFlatButton(gtx, a.fonts, &tu.denyBtn, "Negar", unit.Sp(12), colDangerBg, colDanger, colTextPrimary, colDanger, unit.Dp(10), unit.Dp(4))
			}),
		)
	})
	call := macro.Stop()

	box := image.Rectangle{Max: dims.Size}
	fillRect(gtx.Ops, box, colBgBannerWarn)
	fillRect(gtx.Ops, image.Rect(0, dims.Size.Y-1, dims.Size.X, dims.Size.Y), colWriteMode)
	call.Add(gtx.Ops)
	return dims
}

func (a *App) ensureRowUI(id string) *serverRowUI {
	if r, ok := a.serverRows[id]; ok {
		return r
	}
	r := &serverRowUI{}
	a.serverRows[id] = r
	return r
}
