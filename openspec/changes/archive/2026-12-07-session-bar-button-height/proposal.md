# Proposal

## Why

Na barra da sessão, o botão `Agentes: N` e o botão de modo (`Modo leitura` ou `Modo edição`) ficam lado a lado, mas o de modo é um pouco mais alto. A diferença quebra o alinhamento da barra. Os dois são desenhados por caminhos diferentes: o de modo usa `drawFlatButton`, e o seletor monta o próprio botão em `layoutSwitcherButton`, com um ponto colorido dentro do texto. A causa provável é a correção de centralização do texto (`inkCenteredLabel`), calculada sobre uma linha de Flex com o ponto, o que muda a altura; isso será medido antes de corrigir.

## What Changes

- Os botões `Agentes: N`, `Modo leitura` e `Modo edição` passam a ter exatamente a mesma altura e o mesmo alinhamento vertical na barra da sessão.
- A altura comum é a atual do botão de modo, então o botão de modo não muda; só o `Agentes: N` é ajustado. O valor medido fica no design.
- Só altura e alinhamento vertical mudam. Cor, texto, largura, ponto de estado e comportamento permanecem.
- Um teste de layout mede os três botões renderizados e confirma a mesma altura, e que o centro vertical coincide.
- Não muda: o terminal, a rolagem, as sessões de agente, a colagem de imagem, o seletor (lista, ações, renomear) e a barra em si (30 dp).

## Capabilities

### New Capabilities
<!-- Nenhuma. -->

### Modified Capabilities
- `agent-session-switcher`: o botão do seletor passa a ter a mesma altura dos botões de modo da barra da sessão.

## Impact

- Código: `internal/ui/switcher.go` (`layoutSwitcherButton`), possivelmente um ajuste pequeno em `internal/ui/theme.go` ou `tablayout.go` para compartilhar a altura; `internal/ui/app.go` só se a medição mostrar que o botão de modo precisa de ajuste.
- Testes: novo teste de layout em `internal/ui`.
- Docs: nenhuma mudança de uso; sem novos textos.
