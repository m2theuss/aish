# responsive-layout Specification

## Purpose

Garante que a interface não comprima nem quebre o conteúdo da aba em janelas pequenas, com larguras mínimas, recolhimento da barra lateral e rolagem horizontal quando necessário.

## Requirements

### Requirement: Minimum sizes
A janela SHALL ter tamanho mínimo, a barra lateral SHALL ter largura mínima e o terminal SHALL ter largura mínima em colunas, de modo que textos, colunas de tabelas e a barra da aba nunca sejam espremidos abaixo desses valores.

#### Scenario: Janela no tamanho mínimo
- **WHEN** a janela é reduzida ao tamanho mínimo
- **THEN** as barras e botões continuam legíveis e o terminal mantém a largura mínima em colunas

### Requirement: Sidebar collapses before the terminal is squeezed
Quando o espaço restante para o terminal ficaria abaixo do mínimo, a barra lateral SHALL recolher automaticamente. O usuário SHALL poder reabri-la manualmente, e a escolha manual SHALL ser respeitada enquanto houver espaço.

#### Scenario: Janela estreita
- **WHEN** a janela fica mais estreita do que barra lateral mais terminal mínimo
- **THEN** a barra lateral recolhe e o terminal usa a largura disponível

### Requirement: Horizontal scroll instead of broken text
Se mesmo sem a barra lateral não houver espaço para as colunas mínimas, a área do terminal SHALL oferecer rolagem horizontal, sem quebrar linhas no meio de palavras nem sobrepor colunas.

#### Scenario: Janela menor que as colunas mínimas
- **WHEN** a largura útil é menor que a largura mínima do terminal
- **THEN** o terminal mantém suas colunas e o usuário alcança o resto com rolagem horizontal

### Requirement: Layout verified at small and large sizes
O layout SHALL ser coberto por testes em tamanhos de janela pequenos e grandes e em escalas de zoom diferentes.

#### Scenario: Matriz de tamanhos
- **WHEN** os testes de layout rodam nos tamanhos definidos
- **THEN** nenhum elemento tem largura abaixo do mínimo nem se sobrepõe
