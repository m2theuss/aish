package ui

import (
	"fmt"
	"image"
	"os"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/vault"
)

// ServerModal manages state for the Add / Edit Server modal dialog.
type ServerModal struct {
	Visible   bool
	EditingID string
	Existing  config.ServerEntry

	nameEd         widget.Editor
	hostEd         widget.Editor
	portEd         widget.Editor
	userEd         widget.Editor
	passwordEd     widget.Editor
	keyPathEd      widget.Editor
	passphraseEd   widget.Editor
	defaultAgentEd widget.Editor

	selectedColor string
	authMethod    config.AuthMethod
	errMsg        string

	colorBtns [8]widget.Clickable
	authPwBtn widget.Clickable
	authPkBtn widget.Clickable
	saveBtn   widget.Clickable
	cancelBtn widget.Clickable
	backdrop  widget.Clickable
}

func newServerModal() ServerModal {
	var m ServerModal
	m.nameEd.SingleLine = true
	m.hostEd.SingleLine = true
	m.portEd.SingleLine = true
	m.portEd.Filter = "0123456789"
	m.userEd.SingleLine = true
	m.passwordEd.SingleLine = true
	m.passwordEd.Mask = '•'
	m.keyPathEd.SingleLine = true
	m.passphraseEd.SingleLine = true
	m.passphraseEd.Mask = '•'
	m.defaultAgentEd.SingleLine = true
	return m
}

// OpenAdd resets and opens the modal for adding a brand-new server.
func (m *ServerModal) OpenAdd(defaultAgent string) {
	m.Visible = true
	m.EditingID = ""
	m.Existing = config.ServerEntry{}
	m.nameEd.SetText("")
	m.hostEd.SetText("")
	m.portEd.SetText("22")
	m.userEd.SetText("root")
	m.passwordEd.SetText("")
	m.keyPathEd.SetText("")
	m.passphraseEd.SetText("")
	m.selectedColor = ServerColorPalette[0]
	m.authMethod = config.AuthPassword
	m.defaultAgentEd.SetText(defaultAgent)
	m.errMsg = ""
}

// OpenEdit populates and opens the modal for editing an existing server entry.
func (m *ServerModal) OpenEdit(srv config.ServerEntry) {
	m.Visible = true
	m.EditingID = srv.ID
	m.Existing = srv
	m.nameEd.SetText(srv.Name)
	m.hostEd.SetText(srv.Host)
	m.portEd.SetText(strconv.Itoa(srv.Port))
	m.userEd.SetText(srv.Username)
	m.passwordEd.SetText("")
	m.keyPathEd.SetText("")
	m.passphraseEd.SetText("")
	m.selectedColor = srv.Color
	if m.selectedColor == "" {
		m.selectedColor = ServerColorPalette[0]
	}
	m.authMethod = srv.AuthMethod
	m.defaultAgentEd.SetText(srv.DefaultAgent)
	m.errMsg = ""
}

// Close hides the modal and scrubs transient secret editors.
func (m *ServerModal) Close() {
	m.Visible = false
	m.passwordEd.SetText("")
	m.passphraseEd.SetText("")
	m.errMsg = ""
}

// Layout draws the centered modal card and processes Save / Cancel events.
func (m *ServerModal) Layout(
	gtx layout.Context,
	fonts Fonts,
	catalog *config.CatalogStore,
	v vault.Vault,
	onSaved func(config.ServerEntry),
) layout.Dimensions {
	if m.cancelBtn.Clicked(gtx) {
		m.Close()
		return layout.Dimensions{}
	}
	for i := range m.colorBtns {
		if m.colorBtns[i].Clicked(gtx) && i < len(ServerColorPalette) {
			m.selectedColor = ServerColorPalette[i]
		}
	}
	if m.authPwBtn.Clicked(gtx) {
		m.authMethod = config.AuthPassword
		m.errMsg = ""
	}
	if m.authPkBtn.Clicked(gtx) {
		m.authMethod = config.AuthPrivateKey
		m.errMsg = ""
	}
	if m.saveBtn.Clicked(gtx) {
		if saved, err := m.submit(catalog, v); err != nil {
			m.errMsg = err.Error()
		} else {
			m.Close()
			if onSaved != nil {
				onSaved(saved)
			}
			return layout.Dimensions{}
		}
	}

	full := gtx.Constraints.Max
	// Consume background clicks inside backdrop so terminal/sidebar behind modal cannot be clicked accidentally.
	m.backdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		fillRect(gtx.Ops, image.Rectangle{Max: full}, colBgBackdrop)
		return layout.Dimensions{Size: full}
	})

	cardW := gtx.Dp(unit.Dp(460))
	if cardW > full.X-32 {
		cardW = full.X - 32
	}

	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = cardW
		gtx.Constraints.Max.X = cardW

		macro := op.Record(gtx.Ops)
		dims := layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			title := "Adicionar Servidor SSH"
			if m.EditingID != "" {
				title = "Editar Servidor SSH"
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return drawLabel(gtx, fonts, fonts.UI, unit.Sp(15), colTextPrimary, title, 1)
					})
				}),
				// Nome
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fieldBlock(gtx, fonts, "Nome", func(gtx layout.Context) layout.Dimensions {
						return drawTextInput(gtx, fonts, &m.nameEd, "Ex: Prod Nginx 01", unit.Sp(13))
					})
				}),
				// Paleta de Cor
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fieldBlock(gtx, fonts, "Cor da Aba", func(gtx layout.Context) layout.Dimensions {
						var kids []layout.FlexChild
						for i, hexCol := range ServerColorPalette {
							idx := i
							swCol := parseHexColor(hexCol)
							selected := strings.EqualFold(m.selectedColor, hexCol)
							kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return m.colorBtns[idx].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										sz := gtx.Dp(unit.Dp(22))
										box := image.Rect(0, 0, sz, sz)
										fillRect(gtx.Ops, box, swCol)
										if selected {
											strokeRect(gtx.Ops, box, colTextPrimary, 2)
										} else {
											strokeRect(gtx.Ops, box, colBorder, 1)
										}
										return layout.Dimensions{Size: image.Pt(sz, sz)}
									})
								})
							}))
						}
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, kids...)
					})
				}),
				// Host + Porta
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Flexed(0.72, func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return labeledWidget(gtx, fonts, "IP ou Host", func(gtx layout.Context) layout.Dimensions {
										return drawTextInput(gtx, fonts, &m.hostEd, "203.0.113.10", unit.Sp(13))
									})
								})
							}),
							layout.Flexed(0.28, func(gtx layout.Context) layout.Dimensions {
								return labeledWidget(gtx, fonts, "Porta", func(gtx layout.Context) layout.Dimensions {
									return drawTextInput(gtx, fonts, &m.portEd, "22", unit.Sp(13))
								})
							}),
						)
					})
				}),
				// Usuário
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fieldBlock(gtx, fonts, "Usuário SSH", func(gtx layout.Context) layout.Dimensions {
						return drawTextInput(gtx, fonts, &m.userEd, "ubuntu", unit.Sp(13))
					})
				}),
				// Método de Autenticação
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fieldBlock(gtx, fonts, "Autenticação (salva no Cofre do SO)", func(gtx layout.Context) layout.Dimensions {
						pwActive := m.authMethod == config.AuthPassword
						pwBg, pkBg := colBgInput, colBgInput
						pwBorder, pkBorder := colBorder, colBorder
						if pwActive {
							pwBg = colBgHover
							pwBorder = colAccentBlue
						} else {
							pkBg = colBgHover
							pkBorder = colAccentBlue
						}
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return drawFlatButton(gtx, fonts, &m.authPwBtn, "Senha", unit.Sp(12), pwBg, colBgHover, colTextPrimary, pwBorder, unit.Dp(12), unit.Dp(6))
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return drawFlatButton(gtx, fonts, &m.authPkBtn, "Chave Privada", unit.Sp(12), pkBg, colBgHover, colTextPrimary, pkBorder, unit.Dp(12), unit.Dp(6))
							}),
						)
					})
				}),
				// Campos específicos de Senha vs Chave Privada
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if m.authMethod == config.AuthPassword {
						ph := "Senha SSH"
						if m.EditingID != "" && m.Existing.AuthMethod == config.AuthPassword {
							ph = "(deixe em branco para manter a senha atual)"
						}
						return fieldBlock(gtx, fonts, "Senha", func(gtx layout.Context) layout.Dimensions {
							return drawTextInput(gtx, fonts, &m.passwordEd, ph, unit.Sp(13))
						})
					}
					keyPH := "Caminho da chave (ex: C:\\Users\\voce\\.ssh\\id_ed25519 ou ~/.ssh/id_ed25519)"
					if m.EditingID != "" && m.Existing.AuthMethod == config.AuthPrivateKey {
						keyPH = "(deixe em branco para manter a chave atual no cofre)"
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return fieldBlock(gtx, fonts, "Arquivo de Chave Privada (PEM / OpenSSH)", func(gtx layout.Context) layout.Dimensions {
								return drawTextInput(gtx, fonts, &m.keyPathEd, keyPH, unit.Sp(12))
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return fieldBlock(gtx, fonts, "Passphrase da Chave (opcional)", func(gtx layout.Context) layout.Dimensions {
								return drawTextInput(gtx, fonts, &m.passphraseEd, "Opcional", unit.Sp(13))
							})
						}),
					)
				}),
				// Agente IA padrão (texto livre)
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fieldBlock(gtx, fonts, "Agente CLI Padrão ao digitar @", func(gtx layout.Context) layout.Dimensions {
						return drawTextInput(gtx, fonts, &m.defaultAgentEd, "agy, claude, codex...", unit.Sp(13))
					})
				}),
				// Erro
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if m.errMsg == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return drawLabel(gtx, fonts, fonts.UI, unit.Sp(12), colDanger, m.errMsg, 2)
					})
				}),
				// Ações
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Dimensions{}
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return drawFlatButton(gtx, fonts, &m.cancelBtn, "Cancelar", unit.Sp(13), colBgInput, colBgHover, colTextMuted, colBorder, unit.Dp(14), unit.Dp(7))
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return drawFlatButton(gtx, fonts, &m.saveBtn, "Salvar Servidor", unit.Sp(13), colAccentBlue, colBorderFocus, colTextPrimary, colAccentBlue, unit.Dp(16), unit.Dp(7))
						}),
					)
				}),
			)
		})
		call := macro.Stop()

		box := image.Rectangle{Max: dims.Size}
		fillRect(gtx.Ops, box, colBgModal)
		strokeRect(gtx.Ops, box, colBorder, 1)
		call.Add(gtx.Ops)
		return dims
	})
}

func (m *ServerModal) submit(catalog *config.CatalogStore, v vault.Vault) (config.ServerEntry, error) {
	name := strings.TrimSpace(m.nameEd.Text())
	host := strings.TrimSpace(m.hostEd.Text())
	portStr := strings.TrimSpace(m.portEd.Text())
	user := strings.TrimSpace(m.userEd.Text())

	if name == "" {
		return config.ServerEntry{}, fmt.Errorf("informe o nome do servidor")
	}
	if host == "" {
		return config.ServerEntry{}, fmt.Errorf("informe o IP ou host do servidor")
	}
	port := 22
	if portStr != "" {
		parsed, err := strconv.Atoi(portStr)
		if err != nil || parsed < 1 || parsed > 65535 {
			return config.ServerEntry{}, fmt.Errorf("porta inválida (use 1 a 65535)")
		}
		port = parsed
	}
	if user == "" {
		return config.ServerEntry{}, fmt.Errorf("informe o usuário SSH")
	}

	credRef := m.Existing.CredentialRef
	needVaultWrite := false
	var secret vault.Secret

	switch m.authMethod {
	case config.AuthPassword:
		pw := m.passwordEd.Text()
		if pw == "" {
			if m.EditingID == "" || m.Existing.AuthMethod != config.AuthPassword {
				return config.ServerEntry{}, fmt.Errorf("informe a senha SSH")
			}
		} else {
			secret = vault.NewPasswordSecret(pw)
			needVaultWrite = true
		}
	case config.AuthPrivateKey:
		keyPath := expandHomePath(strings.TrimSpace(m.keyPathEd.Text()))
		passphrase := m.passphraseEd.Text()
		if keyPath == "" {
			if m.EditingID == "" || m.Existing.AuthMethod != config.AuthPrivateKey {
				return config.ServerEntry{}, fmt.Errorf("informe o caminho do arquivo de chave privada")
			}
		} else {
			pemBytes, err := os.ReadFile(keyPath)
			if err != nil {
				return config.ServerEntry{}, fmt.Errorf("erro ao ler chave privada %q: %v", keyPath, err)
			}
			secret = vault.NewPrivateKeySecret(string(pemBytes), passphrase)
			clear(pemBytes)
			needVaultWrite = true
		}
	}

	createdNewRef := false
	if needVaultWrite {
		if credRef != "" {
			if err := v.Set(credRef, secret); err != nil {
				return config.ServerEntry{}, fmt.Errorf("erro ao atualizar cofre do SO: %v", err)
			}
		} else {
			ref, err := v.Put(secret)
			if err != nil {
				return config.ServerEntry{}, fmt.Errorf("erro ao gravar no cofre do SO: %v", err)
			}
			credRef = ref
			createdNewRef = true
		}
	}

	entry := config.ServerEntry{
		ID:            m.EditingID,
		Name:          name,
		Color:         m.selectedColor,
		Host:          host,
		Port:          port,
		Username:      user,
		AuthMethod:    m.authMethod,
		CredentialRef: credRef,
		DefaultAgent:  strings.TrimSpace(m.defaultAgentEd.Text()),
	}

	if m.EditingID == "" {
		saved, err := catalog.AddServer(entry)
		if err != nil {
			if createdNewRef {
				_ = v.Delete(credRef)
			}
			return config.ServerEntry{}, err
		}
		return saved, nil
	}
	return catalog.UpdateServer(entry)
}

func expandHomePath(p string) string {
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~\\") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return home + p[1:]
		}
	}
	return p
}

func fieldBlock(gtx layout.Context, fonts Fonts, label string, w layout.Widget) layout.Dimensions {
	return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return labeledWidget(gtx, fonts, label, w)
	})
}

func labeledWidget(gtx layout.Context, fonts Fonts, label string, w layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return drawLabel(gtx, fonts, fonts.UI, unit.Sp(11), colTextMuted, label, 1)
			})
		}),
		layout.Rigid(w),
	)
}

// TOFUModal renders the Trust On First Use / Mismatch host-key dialog.
type TOFUModal struct {
	acceptBtn widget.Clickable
	rejectBtn widget.Clickable
	backdrop  widget.Clickable
}

// Layout draws the TOFU confirmation dialog for pending.
func (tm *TOFUModal) Layout(gtx layout.Context, fonts Fonts, pending *PendingTOFU) layout.Dimensions {
	if pending == nil {
		return layout.Dimensions{}
	}
	if tm.acceptBtn.Clicked(gtx) {
		pending.Resolve(true)
		return layout.Dimensions{}
	}
	if tm.rejectBtn.Clicked(gtx) {
		pending.Resolve(false)
		return layout.Dimensions{}
	}

	full := gtx.Constraints.Max
	tm.backdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		fillRect(gtx.Ops, image.Rectangle{Max: full}, colBgBackdrop)
		return layout.Dimensions{Size: full}
	})

	cardW := gtx.Dp(unit.Dp(480))
	if cardW > full.X-32 {
		cardW = full.X - 32
	}

	title := "Verificar Chave SSH do Servidor (Primeira Conexão)"
	titleCol := colTextPrimary
	desc := "Este host ainda não consta em known_hosts. Confirme a impressão digital antes de conectar:"
	acceptLabel := "Confiar e Conectar"
	acceptBg := colAccentBlue
	if pending.Prompt.IsMismatch {
		title = "ALERTA: Chave SSH Divergente Detectada!"
		titleCol = colDanger
		desc = "A chave pública apresentada pelo servidor MUDOU em relação ao registro salvo (possível interceptação MITM ou reinstalação do host):"
		acceptLabel = "Substituir Chave e Conectar"
		acceptBg = colDanger
	}

	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = cardW
		gtx.Constraints.Max.X = cardW

		macro := op.Record(gtx.Ops)
		dims := layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return drawLabel(gtx, fonts, fonts.UI, unit.Sp(14), titleCol, title, 2)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return drawLabel(gtx, fonts, fonts.UI, unit.Sp(12), colTextMuted, desc, 3)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					info := fmt.Sprintf("Host: %s (%s)\nTipo: %s\nFingerprint: %s",
						pending.Prompt.Hostname,
						pending.Prompt.RemoteAddr,
						pending.Prompt.KeyType,
						pending.Prompt.FingerprintSHA256,
					)
					return layout.Inset{Bottom: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						m := op.Record(gtx.Ops)
						d := layout.UniformInset(unit.Dp(10)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return drawLabel(gtx, fonts, fonts.Mono, unit.Sp(12), colTextPrimary, info, 5)
						})
						c := m.Stop()
						fillRect(gtx.Ops, image.Rectangle{Max: d.Size}, colBgInput)
						strokeRect(gtx.Ops, image.Rectangle{Max: d.Size}, colBorder, 1)
						c.Add(gtx.Ops)
						return d
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return drawFlatButton(gtx, fonts, &tm.rejectBtn, "Cancelar Conexão", unit.Sp(12), colBgInput, colBgHover, colTextMuted, colBorder, unit.Dp(12), unit.Dp(7))
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return drawFlatButton(gtx, fonts, &tm.acceptBtn, acceptLabel, unit.Sp(12), acceptBg, acceptBg, colTextPrimary, acceptBg, unit.Dp(14), unit.Dp(7))
						}),
					)
				}),
			)
		})
		call := macro.Stop()

		box := image.Rectangle{Max: dims.Size}
		fillRect(gtx.Ops, box, colBgModal)
		strokeRect(gtx.Ops, box, titleCol, 1)
		call.Add(gtx.Ops)
		return dims
	})
}
