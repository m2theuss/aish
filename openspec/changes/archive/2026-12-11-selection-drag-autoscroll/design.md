# Design

## Context

Motivação em `proposal.md`. Estado atual, conferido no código desta árvore (não em números de changes antigas):

**Coordenadas e donos do estado**

| O quê | Onde | Coordenada |
|---|---|---|
| Grade visível, `cols`×`rows` | `terminal.Engine` (`internal/terminal/engine.go`), recalculada a cada quadro em `TerminalView.Layout` e aplicada por `TabSession.Resize` | célula |
| Histórico | `vt.Scrollback` (ring buffer em `third_party/vt/scrollback.go`), tamanho fixado em `NewEngine`: 5000 (`DefaultScrollbackLines`, shell, `ui/session.go`) e 2000 (`agentScrollback`, agentes, `ui/agents.go`) | índice 0 = linha mais antiga guardada |
| Posição da visão | `Engine.scrollOffset` (linhas acima do fim ao vivo); `ScrollLines(delta)` limita a `[0, ScrollbackLen]` e zera em tela alternativa; `Write` soma ao offset as linhas empurradas (`Scrollback.Pushed()`) para ancorar a leitura | linha |
| Seleção | `Engine.selActive`, `selAnchor`, `selFocus` (`terminal.Point`) | X = coluna; Y = "absoluto" = índice no histórico, seguido das linhas da tela (`sbLen + screenY`) |
| Viewport → absoluto | `viewportToAbsoluteLocked(col, viewRow)`: limita `col` a `[0, cols-1]` e `viewRow` a `[0, rows-1]`, Y = `sbLen - offset + viewRow` | |
| Pixels → célula | `TerminalView.handlePointer`: `col = (x - padX)/cellW`, `row = (y - padY)/cellH`; `padX` já desconta `scrollX` (rolagem horizontal); `padY` = `termPadYDp` (6 dp) | pixel → célula |
| Arraste | `TerminalView.dragging`: `Press` com botão primário chama `StartSelection`; `Drag` chama `UpdateSelection`; `Release`/`Cancel` zera | |
| Cópia | `Engine.SelectedText()` percorre de `start.Y` a `end.Y` em coordenadas absolutas, então já copia linhas fora da tela | |

**Por que o arraste não acompanha o histórico.** O Gio entrega `Drag` ao handler que recebeu o `Press` mesmo com o ponteiro fora da área (`third_party/gioui.org/io/input/pointer.go`: `p.handlers` só muda quando `!p.pressed`), e fora da janela também: o Windows usa `SetCapture` (`app/os_windows.go`) e X11/Wayland têm grab implícito com botão pressionado. Então as coordenadas chegam, mas negativas ou além da grade, e `viewportToAbsoluteLocked` as prende à primeira ou última linha visível. Nada rola e, com o ponteiro parado, não chega evento nenhum.

**Deriva da seleção com histórico cheio.** Enquanto o ring não está cheio, o Y absoluto de uma linha é estável (ela sai da tela para `sbLen` e `sbLen` cresce junto). Com o ring cheio, cada linha nova descarta a mais antiga e todos os índices diminuem 1, mas `selAnchor`/`selFocus` não mudam: a seleção desliza. Isso foi concluído pela leitura do código (`Scrollback.Line(index)` relativo a `head`), não reproduzido; a tarefa 1.1 confirma com um teste antes da correção.

**`Ctrl+Shift+A`.** Nenhum handler do aish trata essa combinação: os únicos `key.Filter` com nome fora de `terminal_view.go` são o Esc do campo de renomear e os atalhos de zoom (`+ = - _ 0`) em `zoominput.go`. Em `TerminalView.handleKeyPress`, o ramo `ctrl && len(e.Name) == 1` não olha `shift`, então `Ctrl+Shift+A` envia `0x01` como `Ctrl+A`. Fica fora desta change (ver proposal) e ganha um teste de regressão.

**Como os testes já exercitam entrada.** `internal/ui/scroll_test.go` tem `inputHarness`: um `TerminalView` desenhado com o `input.Router` real do Gio, com `Queue` de `pointer.Event`/`key.Event` e `frame()`. O roteador expõe `WriteClipboard()` (o que foi copiado) e `WakeupTime()` (próximo quadro agendado por `op.InvalidateCmd`). Esses testes são `//go:build !windows` porque `connectedTab` sobe o servidor SSH de teste com `sh`. Testes do motor (`internal/terminal/scroll_test.go`) e testes de funções puras em `internal/ui` sem build tag rodam também no Windows.

## Goals / Non-Goals

**Goals:**
- Rolagem automática dirigida por quadros do Gio, sem goroutine nem timer próprio.
- Lógica de borda e de velocidade em funções puras testáveis sem janela, SSH ou relógio real.
- Coordenadas de seleção que sobrevivem ao descarte de linhas do ring, sem mudar o vt.

**Non-Goals:**
- `Ctrl+Shift+A` / selecionar tudo; rolagem horizontal automática; seleção por palavra/linha (duplo/triplo clique); seleção retangular.
- Otimizar `IsSelected` (um `RLock` por célula em `drawGrid`); só não pode piorar.
- Seleção em tela alternativa além do que existe hoje.

## Decisions

### 1. A rolagem automática vive em `TerminalView`, movida pelo quadro

`TerminalView` passa a guardar a última posição do ponteiro durante o arraste (em pixels, já no espaço do handler) e o instante do último passo de rolagem. Em cada `Layout`, depois de `processEvents`, se `dragging` e o ponteiro está fora da faixa vertical do texto e a tela em foco não está em tela alternativa: calcula quantas linhas rolar pelo tempo decorrido, chama `ScrollLines`, estende a seleção para a linha da borda e executa `op.InvalidateCmd{At: agora + intervalo}` para garantir o próximo quadro com o ponteiro parado.

*Alternativa:* goroutine com `time.Ticker` chamando `tab.invalidate()`. Rejeitada: estado compartilhado com o laço de quadros, mais um ponto de encerramento por aba e nenhum ganho; o Gio já oferece o agendamento.

*Alternativa:* rolar no próprio evento `Drag`. Rejeitada: sem movimento não há evento, e o cenário do ponteiro parado falharia.

### 2. Bordas e velocidade em funções puras

- `dragEdge(y, padY, rows, cellH) (dir, distRows int)`: acima quando `y < padY`, abaixo quando `y >= padY + rows*cellH`; a distância é em linhas (arredondada para cima, mínimo 1). A faixa usa a grade efetiva, não a altura da view, então a sobra abaixo da última linha e a barra de composição contam como "abaixo" (com a janela maximizada, o ponteiro sempre alcança o padding inferior).
- `autoScrollLines(distRows int, elapsed time.Duration, carry) (n int, carry)`: taxa = `base × min(distRows, cap)` linhas por segundo, acumulando a fração entre quadros. Valores iniciais: intervalo de agendamento 50 ms, `base` 15 linhas/s, `cap` 8 (até 120 linhas/s). Ajustáveis sem mudar a spec.

Por usar tempo decorrido (`gtx.Now`) e acumulador, quadros extras causados por saída nova não aceleram a rolagem (requisito de velocidade).

*Alternativa:* passo fixo por quadro. Rejeitada: a velocidade dependeria da taxa de quadros e da saída do programa.

### 3. Seleção na borda

Durante a rolagem, o foco da seleção vai para a linha 0 (para cima) ou `rows-1` (para baixo), com a coluna do ponteiro limitada à grade, pelo mesmo `UpdateSelection` de hoje. Ao chegar ao limite do histórico, `ScrollLines` já prende o offset; a seleção continua sendo atualizada e nada mais acontece. Ao voltar para dentro, o caminho normal de `Drag` assume. `Release`/`Cancel` zeram `dragging` e o relógio, encerrando os agendamentos.

### 4. Roda durante o arraste

No ramo `pointer.Scroll` de `handlePointer`, depois de `ScrollLines`, se `dragging`, chama `UpdateSelection` com a célula sob a última posição conhecida do ponteiro. O `WheelToAgent` (tela alternativa) não muda.

### 5. Coordenadas estáveis: base = linhas descartadas

O `Engine` passa a guardar os pontos da seleção como Y estável = `descartadas + yAbsoluto`, em que `descartadas = Scrollback.Pushed() - ScrollbackLen()` (linhas que o ring já jogou fora). Na leitura (`IsSelected`, `SelectedText`, `HasSelection`) converte de volta subtraindo as descartadas atuais. Se o início caiu abaixo de 0, vira `(0, 0)`; se o fim também caiu, a seleção é desfeita. A API pública (`StartSelection`, `UpdateSelection` em coordenadas de viewport) não muda.

`ClearScrollback` (ED 3, usado por `clear`) zera o ring sem mexer em `pushed`; as descartadas saltam e a seleção que estava no histórico some pela mesma regra, o que é o resultado certo.

*Alternativa:* deslocar `selAnchor`/`selFocus` em `Write` pelo número de linhas descartadas, como já é feito com `scrollOffset`. Viável, mas espalha a correção por todo ponto que mexe no ring (Write, Resize, clear); a base derivada de `Pushed()` é calculada num lugar só.

*Alternativa:* mudar o vt para expor um índice global. Rejeitada: `Pushed()` já existe no patch local e basta.

## Risks / Trade-offs

- [Rolagem rápida demais ou lenta demais na prática] → constantes isoladas em `autoScrollLines`, cobertas por teste de tabela; ajuste manual em Windows e Linux na tarefa de verificação.
- [`InvalidateCmd` mantém quadros a ~20 Hz enquanto o botão está pressionado fora da área] → só nesse estado; para no `Release`, ao voltar para dentro ou em tela alternativa. Fora disso, nenhum custo novo (meta de 60 FPS e RAM em repouso inalteradas).
- [`Pointer.Cancel` sem `Release` (janela perde o foco)] → tratado como `Release`, como já é hoje.
- [A sobra entre a última linha e a borda inferior conta como "abaixo"] → é o comportamento esperado de terminais; a distância mínima é 1 linha, então a velocidade ali é a mínima.
- [Testes de UI com o roteador real são `!windows`] → a lógica de borda, velocidade e coordenadas estáveis fica em testes que rodam nos dois sistemas; o harness valida a integração no Linux/CI e a verificação manual cobre o Windows (`SetCapture`).

## Migration Plan

Sem migração de dados nem configuração. Reverter é reverter o commit; nada persiste.
