# Tasks

## 1. Seleção estável com o histórico cheio (motor)

- [x] 1.1 Em `internal/terminal/scroll_test.go`, adicionar o teste `TestSelectionStaysOnTextWhenFullHistoryDropsLines` (motor com 100 linhas de histórico, 300 escritas, seleção de três linhas no meio do histórico, mais 50 escritas) e confirmar que ele FALHA hoje com `go test ./internal/terminal -run TestSelectionStays -count=1`, registrando no PR a saída que comprova a deriva
- [x] 1.2 Em `internal/terminal/engine.go`, guardar `selAnchor`/`selFocus` como Y estável (`Scrollback.Pushed() - ScrollbackLen() + yAbsoluto`) e converter de volta em `IsSelected`, `SelectedText` e `HasSelection`, recortando o início em `(0, 0)` e desfazendo a seleção quando o fim sai do histórico; verificar que o teste 1.1 passa
- [x] 1.3 Adicionar testes em `internal/terminal/scroll_test.go` para: seleção totalmente descartada (`HasSelection` falso, `SelectedText` vazio), seleção parcialmente descartada (começa na linha mais antiga guardada) e `\x1b[3J` (limpar histórico) desfazendo a seleção que estava nele; verificar com `go test ./internal/terminal -count=1` no Windows e no Linux, junto com `TestEngineANSITrueColorScrollbackSelectionAndRecentLines` sem alteração
- [x] 1.4 Adicionar teste de motor que inicia a seleção, chama `ScrollLines(100)`, estende com `UpdateSelection(col, 0)` e confere que `SelectedText()` tem mais linhas que a tela e começa no texto que estava fora dela; verificar com `go test ./internal/terminal -count=1`

## 2. Funções puras de borda e velocidade (UI)

- [x] 2.1 Criar em `internal/ui` (arquivo novo, por exemplo `autoscroll.go`) `dragEdge(y, padY, rows, cellH)` e `autoScrollLines(distRows, elapsed, carry)` com as constantes do design (intervalo 50 ms, 15 linhas/s por linha de distância, limite 8), e verificar com `go build ./...`
- [x] 2.2 Criar `internal/ui/autoscroll_test.go` SEM build tag, com testes de tabela: dentro da grade → sem direção; `y < padY` → para cima; `y >= padY+rows*cellH` → para baixo; distância mínima 1; velocidade cresce com a distância e satura no limite; soma de muitos `elapsed` pequenos dá o mesmo total que um `elapsed` grande (independência de quadros); verificar com `go test ./internal/ui -run 'DragEdge|AutoScroll' -count=1` no Windows e no Linux

## 3. Rolagem automática e roda durante o arraste (TerminalView)

- [x] 3.1 Em `internal/ui/scroll_test.go`, dar ao `inputHarness` um relógio controlável (campo `now` usado em `frame()`, avançado pelo teste) e helpers `press(x, y)`, `dragTo(x, y)` e `release()`; verificar que os testes de roda existentes continuam passando com `go test ./internal/ui -run Wheel -count=1` no Linux
- [x] 3.2 Em `internal/ui/terminal_view.go`, guardar em `TerminalView` a última posição do ponteiro durante o arraste e o relógio/acumulador da rolagem; em `Layout`, após `processEvents`, aplicar `dragEdge` + `autoScrollLines`, chamar `ScrollLines`, estender a seleção para a linha da borda e executar `op.InvalidateCmd{At: gtx.Now + 50ms}`; não fazer nada em tela alternativa; zerar o estado em `Release`/`Cancel`. Verificar com os testes de 3.3
- [x] 3.3 Adicionar ao `scroll_test.go` (`!windows`) com o harness: (a) arrastar para cima e avançar o relógio 1 s faz o offset crescer e `Ctrl+Shift+C` grava em `WriteClipboard()` um texto que começa numa linha antes invisível e termina na linha do `Press`; (b) com o ponteiro parado fora, `WakeupTime()` reporta um próximo quadro agendado; (c) após `release()`, avançar o relógio não muda o offset e `WakeupTime()` não agenda mais; (d) ponteiro de volta para dentro para a rolagem; (e) ao atingir o início do histórico o offset fica igual a `ScrollbackLen()` e a seleção inclui a linha mais antiga; (f) arrastar para baixo com a visão rolada reduz o offset. Verificar com `go test ./internal/ui -run 'Drag|Autoscroll' -count=1` no Linux
- [x] 3.4 Adicionar teste (`!windows`) em que, durante o arraste, muita saída chega gerando quadros extras com o relógio avançando o mesmo tempo, e o número de linhas roladas por segundo fica igual ao do caso sem saída (dentro de 1 linha); verificar com o mesmo comando
- [x] 3.5 No ramo `pointer.Scroll` de `handlePointer`, quando `dragging`, estender a seleção até a célula sob a última posição do ponteiro após `ScrollLines`; adicionar teste com harness (botão pressionado, três notches de roda para cima sem mover) que confere a seleção incluindo as linhas novas; verificar com `go test ./internal/ui -run Wheel -count=1` no Linux
- [x] 3.6 Adicionar testes (`!windows`) de tela alternativa e de agente: shell com `\x1b[?1049h` + arraste para cima não muda o offset nem agenda quadros e a seleção fica na linha 0; agente com tela normal (`agentWheelHarness` com `printLoop`) rola o histórico do agente e mantém `sess.Engine.ScrollOffset()` do shell; verificar com `go test ./internal/ui -run 'Drag|Autoscroll' -count=1` no Linux

## 4. Ctrl+Shift+A sem mudança

- [x] 4.1 Adicionar teste (`!windows`, harness, ao lado dos testes de `paste_test.go`) que pressiona `Ctrl+Shift+A` com uma seleção ativa e com agente capturando a entrada (`agentCapturing`), e confere que o programa recebe `0x01` e que `TerminalView` não cria nem altera seleção; verificar com `go test ./internal/ui -run CtrlShiftA -count=1` no Linux

## 5. Documentação

- [x] 5.1 Atualizar o item "Histórico" em `docs/usage.md` e `docs/pt-BR/uso.md` com: arrastar a seleção para fora da área rola o histórico (mais rápido quanto mais longe), a roda durante o arraste estende a seleção, nada disso em tela cheia; verificar que os dois arquivos dizem a mesma coisa e que nenhum menciona `Ctrl+Shift+A` como selecionar tudo

## 6. Verificação integrada

- [ ] 6.1 Rodar `go vet ./...` e `go test -count=1 ./...` no Windows (`CGO_ENABLED=0`) e no Linux (`CGO_ENABLED=1`) e verificar que tudo passa
- [ ] 6.2 Verificação manual no Windows e no Linux (X11 ou Wayland): com `seq 1 3000` no shell e com um agente imprimindo saída longa, arrastar a seleção para acima da janela e soltar fora dela, copiar com `Ctrl+Shift+C` e colar num editor; conferir que o texto começa fora da tela inicial, que a velocidade é controlável e que a rolagem para ao soltar; anotar no PR qualquer ajuste de constantes feito em `autoScrollLines`
