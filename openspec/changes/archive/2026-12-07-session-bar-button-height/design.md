# Design

## Context

A barra da sessão (`layoutSessionMicroBar`, 30 dp) coloca em um `Flex` com alinhamento `Middle`: informações do servidor, o nome da sessão em primeiro plano, o botão `Agentes: N` (`layoutSwitcherButton`) e o botão de modo (`drawFlatButton`, padding 9 dp por 3 dp, fonte 11 sp). O botão de modo é um `drawFlatButton` com `inkCenteredLabel` em volta só do texto. O seletor repete o mesmo padding, mas envolve em `inkCenteredLabel` uma linha `Flex` com um ponto de 8 dp, um espaçador e o texto. `inkCenteredLabel` calcula o preenchimento pela base do texto (`Baseline`); a base de um `Flex` com um filho sem base difere da do texto puro, então o preenchimento de tinta resultante muda a altura do botão. Isso é uma hipótese a confirmar medindo.

## Medição (tarefa 1.1)

Medido em Linux com a fonte embutida, nos mesmos limites da barra (altura mínima 0), com 1, 3 e 12 sessões, em zoom 70%, 100% e 150% e em escalas de tela 1, 1.25, 1.5, 1.75, 2 e 2.25, e também dentro de `layoutSessionMicroBar` com um agente em primeiro plano. Resultado: os três botões têm a mesma altura em todas as combinações (por exemplo, 20 px em 100%: `Agentes: N` 87x20, `Modo leitura` 75x20, `Modo edição` 68x20). A hipótese da causa não se confirmou: a altura em pixels já é igual aqui, então a diferença vista na tela não vem do tamanho da caixa nesta plataforma.

## Goals / Non-Goals

**Goals:**
- Mesma altura e mesmo centro vertical para os três botões.
- Teste que falha se alguém voltar a divergir.

**Non-Goals:**
- Mudar cores, texto, largura, ponto de estado, comportamento, a altura da barra, o terminal, a rolagem, as sessões de agente, a colagem de imagem ou o seletor em si.

## Decisions

- **Medir antes de corrigir:** a primeira tarefa mede a altura real de cada botão com o mesmo `layout.Context` do teste, para confirmar a causa e registrar os valores. Se a hipótese estiver errada, o ajuste segue a causa medida, ainda limitado a altura e alinhamento.
- **Altura de referência:** a do botão de modo atual. O pedido diz que os botões de modo estão mais altos que o `Agentes: N`, então o seletor é levado a essa altura, e o botão de modo, usado em outros pontos da UI via `drawFlatButton`, não é tocado. Suposição registrada: se a medição mostrar o contrário, vale o mesmo critério (o seletor se ajusta ao botão de modo).
- **Como igualar:** `layoutSwitcherButton` passa a medir o texto sozinho com `inkCenteredLabel` (como `drawFlatButton`) e a desenhar o ponto ao lado com centralização vertical própria, em vez de envolver o `Flex` inteiro. Alternativa descartada: altura fixa em dp para os dois botões, que quebraria com zoom e fontes diferentes.
- **Teste:** `TestSessionBarButtonsShareTheSameHeight` renderiza a barra (modo leitura e edição, 1 e 3 sessões, zoom normal e ampliado), captura as dimensões dos três botões por uma função auxiliar que devolve as caixas e compara altura e centro vertical, com tolerância zero em pixels.

## Risks / Trade-offs

- A altura depende da fonte embutida e do zoom; o teste mede nas mesmas condições de uso, então acompanha mudanças futuras de fonte.
- Expor as caixas dos botões para o teste exige uma pequena função auxiliar sem efeito visual.

## Open Questions

- Nenhuma. Se a medição mostrar altura igual em modo leitura e diferente em modo edição, ou o inverso, o ajuste cobre os dois modos.
