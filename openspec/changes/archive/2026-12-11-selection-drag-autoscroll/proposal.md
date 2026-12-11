# Proposal

## Why

Hoje, ao arrastar a seleção com o botão esquerdo para cima ou para baixo da área do terminal, a visão não rola: a seleção para na primeira (ou última) linha visível e não dá para copiar um trecho maior que a tela sem soltar o botão, rolar com a roda e começar de novo. Isso vale para o shell SSH e para os agentes locais, que justamente produzem saídas longas que o usuário quer copiar.

Na leitura do código também apareceu um problema vizinho que a rolagem automática tornaria mais visível: quando o histórico já está cheio (5000 linhas no shell, 2000 nos agentes) e chega saída nova, a seleção existente desliza para outras linhas, porque as coordenadas dela são índices no histórico e o histórico descarta as linhas mais antigas.

## What Changes

- Arrastar a seleção para fora da área do texto (acima da primeira linha ou abaixo da última) SHALL rolar o histórico da tela em foco continuamente, mesmo com o ponteiro parado, e estender a seleção até a linha que entra na tela. A velocidade cresce com a distância do ponteiro até a borda e não depende da taxa de quadros nem da chegada de saída nova.
- Soltar o botão, voltar o ponteiro para dentro da área ou chegar ao limite do histórico para a rolagem automática.
- Girar a roda do mouse durante o arraste SHALL estender a seleção até a posição do ponteiro (hoje a seleção só é atualizada no próximo movimento).
- A seleção SHALL continuar marcando o mesmo texto quando saída nova chega com o histórico cheio; se as linhas selecionadas saírem do histórico, a seleção é recortada (ou desfeita, se nada dela sobrou).
- Em tela alternativa (vim, htop, agentes em tela cheia) não há rolagem automática: o comportamento atual (seleção limitada à tela visível) continua.
- Copiar com `Ctrl+Shift+C`, `Ctrl+C` com seleção ou clique direito copia todo o trecho selecionado, inclusive as linhas que ficaram fora da tela.
- **Fora do escopo:** `Ctrl+Shift+A` (selecionar tudo). Não conflita com nenhum atalho do aish, mas hoje ele cai no ramo genérico de `Ctrl+<letra>` e envia `^A` (0x01) ao shell ou ao agente, como `Ctrl+A`. Associá-lo a "selecionar tudo" mudaria o que chega ao programa e exige decisões próprias (o que é "tudo" em tela alternativa, no agente, com linhas em branco no fim). Fica para uma change separada; esta change SHALL NOT alterar o comportamento de `Ctrl+Shift+A`.
- Rolagem horizontal automática (quando o terminal é mais largo que a janela) também fica fora.

## Capabilities

### New Capabilities

_Nenhuma._

### Modified Capabilities

- `terminal-scrollback-navigation`: passa a cobrir a navegação do histórico durante o arraste da seleção (rolagem automática nas bordas, roda durante o arraste) e a estabilidade da seleção quando o histórico cheio descarta linhas. Os requisitos atuais (roda, tela alternativa, posição de leitura estável, zoom com Ctrl) não mudam; os novos entram como requisitos adicionados.

## Impact

- `internal/ui/terminal_view.go`: `TerminalView` (estado do arraste, última posição do ponteiro, relógio da rolagem automática), `handlePointer` e `Layout` (agendamento de novo quadro enquanto o ponteiro está fora da área).
- `internal/terminal/engine.go`: `Engine` (campos `selAnchor`/`selFocus`, `viewportToAbsoluteLocked`, `IsSelected`, `SelectedText`) para coordenadas de seleção estáveis com o histórico cheio, usando `Scrollback.Pushed()` do vt local (`third_party/vt`, já corrigido; nenhuma mudança no vt).
- Testes: `internal/terminal` (motor, roda em Windows e Linux), testes de funções puras em `internal/ui` sem build tag, e testes com o roteador de entrada real do Gio em `internal/ui/scroll_test.go` (`//go:build !windows`, como os testes de roda atuais).
- Documentação de uso: `docs/usage.md` e `docs/pt-BR/uso.md`.
- Sem novas dependências, sem impacto em SSH, MCP, cofre ou servidores remotos.
