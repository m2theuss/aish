# Design

## Context

- A roda já é tratada em `terminal_view.go` (`pointer.Scroll` chama `ScrollLines(±3)` na engine em foco), e a engine rola corretamente em teste direto (500 linhas geram 477 de scrollback; `ScrollLines` move o offset). Portanto a falha relatada (roda sem efeito com resposta longa) ainda não tem causa confirmada: as hipóteses são evento de roda não entregue (faixa `ScrollY` do filtro, escala dos eventos por plataforma, ordem das áreas de ponteiro depois do zoom global), visão em agente (histórico de 2000 linhas e aplicações que redesenham a tela) ou offset que não acompanha saída nova.
- `ScrollLines` não faz nada em tela alternativa, o que já é o comportamento desejado. O offset não é ajustado quando chega saída nova, então a visão deriva enquanto o usuário lê.
- Colar: Ctrl+Shift+V e clique direito sem seleção já pedem a área de transferência, e o resultado entra como `KeyPaste`, enviado cru ao shell ou ao PTY do agente. O emulador (`charmbracelet/x/vt` v0.1.2) conhece o modo 2004 internamente (`isModeSet`), mas a engine do aish não o expõe.
- Layout: barra lateral fixa em 252 dp, janela inicial 1040x680 sem tamanho mínimo, terminal força mínimo de 20 colunas e 4 linhas e nunca recolhe nada.

## Goals / Non-Goals

**Goals:**
- Roda rolando o histórico em Windows e Linux, estável durante a leitura.
- Colar fiel no shell e nos agentes por clique direito e Ctrl+Shift+V.
- Layout que não comprime o conteúdo, com mínimos explícitos e rolagem horizontal como último recurso.

**Non-Goals:**
- Alterar o gatilho `@`, sessões SSH, TOFU, ponte MCP, modo leitura e edição.
- Reflow de linhas já escritas ao mudar a largura, e selecionar texto com rolagem horizontal automática.
- Encaminhar a roda como eventos de mouse para aplicações em tela alternativa (fora de escopo; só garantir que não haja interferência).

## Decisions

1. **Reproduzir antes de corrigir a roda.** O primeiro passo é um teste com o roteador de entrada do Gio injetando eventos `pointer.Scroll` sobre o `TerminalView` (shell e agente), para achar onde o evento se perde. A correção segue a causa encontrada; se for a faixa do filtro, ampliar `ScrollY` e usar o valor do evento em linhas. Alternativa descartada: trocar a roda por teclado, que não resolve o pedido.
2. **Ancorar a visão.** A engine passa a somar ao `scrollOffset` o número de linhas novas que entraram no scrollback enquanto `scrollOffset > 0`, limitado ao tamanho do histórico, para o texto lido não mudar de linha. Digitar, enviar e chegar ao fim voltam a `scrollOffset = 0` (já existe `ScrollToBottom` no envio). Alternativa descartada: saltar ao fim a cada saída, que impede ler o histórico.
3. **Passo da roda proporcional.** Usar o delta do evento convertido em linhas (mínimo 1, padrão 3) em vez de constante fixa, para teclados e touchpads de alta resolução.
4. **Colagem entre colchetes.** Expor na `Engine` um `BracketedPaste() bool` com o estado do modo 2004 da tela em foco (a primeira investigação é se o emulador permite lê-lo por callback ou consulta; se não, rastrear `CSI ? 2004 h/l` na saída). Em `TabSession.HandleKey`, para `KeyPaste` enviado ao SSH ou ao agente, envolver o texto em `ESC[200~ ... ESC[201~` quando o modo estiver ativo, e remover `ESC` e outros controles do texto colado para impedir injeção de sequências. Sem o modo, enviar como hoje. O caminho da composição `@` não muda.
5. **Clique direito.** Manter a semântica atual (com seleção copia, sem seleção cola) e garantir que, com um agente em foco, o `ReadCmd` seja entregue ao terminal do agente. É uma suposição registrada: o clique direito não cola por cima de uma seleção ativa.
6. **Mínimos de layout.** Janela com tamanho mínimo (por exemplo 640x420 dp), barra lateral entre 200 e 252 dp, terminal com 40 colunas no mínimo. Se `largura da janela - barra lateral < colunas mínimas * largura da célula`, a barra lateral recolhe sozinha (estado automático distinto da escolha manual do botão). Valores finais são fixados nos testes.
7. **Rolagem horizontal como último recurso.** Abaixo das colunas mínimas o terminal mantém `cols = mínimo` e a visão ganha deslocamento horizontal em pixels (roda com Shift, teclas e barra fina), clipado à área. O desenho da grade passa a descontar esse deslocamento; seleção e posição do cursor usam coordenadas já corrigidas.
8. **Textos fixos novos** (se houver) vão ao catálogo `internal/i18n` em inglês e português, sem travessões.

## Risks / Trade-offs

- A causa real da roda sem efeito pode estar na entrega de eventos do Gio por plataforma; por isso o teste de reprodução vem primeiro e a tarefa de correção depende dele.
- Ancorar a visão mexe no cálculo do scrollback; testar com saída intensa e com limite do histórico cheio (linhas descartadas).
- Remover controles do texto colado pode alterar colagens com tabulações; preservar `\t` e quebras de linha.
- Rolagem horizontal e seleção: coordenadas de seleção devem considerar o deslocamento; coberto por testes.
- O recolhimento automático da barra lateral pode surpreender; o botão `<<`/`>>` continua reabrindo e a escolha manual é respeitada enquanto houver espaço.
