# Tasks

## 1. Valor e passo da roda

- [x] 1.1 Criar `internal/ui/wheelstep.go` com `wheelStep atomic.Int32`, constantes `wheelStepMin=1`, `wheelStepMax=10`, `wheelStepDefault=1`, `WheelStep()`, `SetWheelStep(n)` (limita a 1..10) e `ResetWheelStep()`; verificar com teste unitário que `SetWheelStep(0)`→1, `SetWheelStep(11)`→10 e `SetWheelStep(5)`→5.
- [x] 1.2 Em `internal/ui/terminal_view.go`, extrair `wheelDirection(dy)` (±1/0, a lógica atual) e fazer `historyWheelLines(dy)` devolver `wheelDirection(dy) * WheelStep()`; atualizar o comentário. Verificar ajustando o teste de `autoscroll_test.go` (linhas ~66-73) para cobrir passo 1 (padrão) e passo 7 (±7), com `t.Cleanup(ResetWheelStep)`.
- [x] 1.3 Em `handlePointer` (`pointer.Scroll`), passar `wheelDirection(e.Scroll.Y)` para `tab.WheelToAgent` e `historyWheelLines(e.Scroll.Y)` para `ScrollLines`; não mexer em `wheelLines` nem na rolagem horizontal. Verificar em `scroll_test.go` (harness `inputHarness`): com passo 5, três giros para cima no shell com 400 linhas deixam `ScrollOffset()==15`; com passo 4, um giro num agente em tela normal sobe 4 linhas no agente e 0 no shell.
- [x] 1.4 Adicionar em `scroll_test.go` variantes de `TestAltScreenAgentGetsTheWheelAsMouseReports` e `TestAltScreenAgentWithoutMouseGetsArrowKeys` com passo 10, verificando que o agente recebe exatamente um relatório `\x1b[<64;` / uma seta `\x1b[A` por giro (capturar um byte a mais com timeout curto e confirmar que não chegou segundo evento); confirmar que `TestShellWheelBehaviorIsUnchangedByAgentSupport` e `TestWheelDuringDragExtendsTheSelection` continuam passando com o padrão (`go test ./internal/ui -run 'Wheel|AltScreen'`).

## 2. Persistência

- [x] 2.1 Em `wheelstep.go`, adicionar `settingsWheelKey = "wheelLines"`, `loadSavedWheelStep(dir)` (1 para ausente/corrompido/fora de 1..10/não inteiro) e `saveWheelStep(dir, n)` via `settings.Set`; verificar com testes de tabela no estilo de `zoommenu_test.go` (ausente, corrompido, 0, 11, -3, 2.5, `"abc"` → 1; 7 → 7) e que `zoom` e idioma salvos continuam sendo lidos.
- [x] 2.2 Adicionar `wheelPersist` (igual a `zoomPersist`) no `App`, `restoreWheelStep()` chamado junto de `restoreZoom()` em `app.go`, `trackWheelStep()` por quadro em `Layout` e `FlushWheelStep()` com `time.AfterFunc(zoomSaveDelay, ...)`; chamar `FlushWheelStep()` em `window_gio.go` ao lado de `FlushZoom()`. Verificar com testes: mudar para 7 e chamar `FlushWheelStep()` grava `"wheelLines": 7` mantendo `zoom`; `FlushWheelStep()` sem mudança não grava; novo `App` com o arquivo salvo inicia com `WheelStep()==7`.

## 3. Botão e popup na barra superior

- [x] 3.1 Adicionar a chave i18n `wheel.level` = `"↕ %d"` em EN e PT-BR em `internal/i18n/catalog.go`; verificar com teste que `i18n.T("wheel.level", 3) == "↕ 3"` nos dois idiomas.
- [x] 3.2 Criar `internal/ui/wheelmenu.go` com `wheelMenuUI` (`open`, `levelBtn`, `minusBtn`, `plusBtn`, `backdrop`, `focusTag`, `rect`), `layoutWheelStepButton` (via `drawFlatButton`, mesmo estilo do zoom) e `wheelMenuState(gtx)` (clique no botão alterna; `−`/`+` chamam `SetWheelStep(WheelStep()∓1)`); abrir este popup fecha o de zoom e vice-versa. Inserir o botão em `app.go` entre `layoutZoomLevelButton` e o botão "Sobre", e chamar `wheelMenuState` junto de `zoomMenuState`. Verificar com teste no harness de `zoommenu_test.go`: abrir, `+` duas vezes → `WheelStep()==3` e popup aberto; limites 10 e 1 respeitados; abrir um popup fecha o outro.
- [x] 3.3 Implementar `layoutWheelMenu(gtx, barH)`: backdrop clicável que fecha sem mudar o valor, cartão alinhado à direita abaixo da barra (`x = largura − w − 8dp`, `x ≥ 0`, `y = barH + 2dp`, ~120dp de largura) com `zoomGlyphButton` para `−`/`+` e o número central; chamar logo após `layoutZoomMenu` em `Layout`. Verificar com testes: clique no backdrop fecha mantendo o valor; o `rect` fica dentro da janela em 640×420, 1100×700 e 1920×1080 com zoom 60/100/250.
- [x] 3.4 Implementar `Esc`: ao abrir, `key.FocusCmd` no `focusTag` do popup com filtro de `key.NameEscape`; ao fechar por qualquer caminho, `RequestFocus()` no `TerminalView` da aba ativa. Verificar com teste: com o popup aberto, enfileirar `Esc` fecha o popup, nenhum byte chega ao shell (engine/PTY de teste) e a tecla seguinte vai para o terminal.
- [x] 3.5 Verificar o layout da barra na largura mínima (640dp) com zoom 100% e 250%: botões de zoom, `↕ 10`, "Sobre" e idioma sem sobreposição (teste no estilo dos testes de `responsive`/layout existentes).

## 4. Documentação

- [x] 4.1 Atualizar `docs/usage.md` e `docs/pt-BR/uso.md` (itens "Scrollback"/"Histórico" e a lista da barra superior perto do zoom): botão `↕ N`, popup `− N +`, faixa 1..10, padrão 1, fecha com clique fora ou `Esc`, salvo em `settings.json` (`wheelLines`), e que agentes em tela cheia continuam recebendo 1 passo por giro. Esses arquivos já têm alterações locais não commitadas: editar por cima delas sem descartá-las. Verificar relendo os dois trechos e conferindo que EN e PT-BR dizem o mesmo.

## 5. Integração

- [x] 5.1 Rodar `go vet ./...` e `go test -count=1 ./...` e verificar que tudo passa.
- [ ] 5.2 Verificação manual no Linux (não bloqueia a implementação): abrir o app, mudar para 5, conferir 5 linhas por giro no shell e num agente em tela normal, 1 passo no Claude Code em tela cheia, `Esc` e clique fora fecham, valor restaurado ao reabrir; registrar o resultado.
- [ ] 5.3 Verificação manual no Windows 10/11 (não bloqueia a implementação): mesmo roteiro da 5.2 com ConPTY; registrar o resultado.
- [x] 5.4 Validar a change com `openspec validate wheel-lines-per-notch --strict` e verificar que não há erros.

## Workflow follow-up

- Commit em português no estilo do repo, por exemplo: `feat(terminal): configurable lines per wheel notch`.
- Arquivar a change depois da revisão.
