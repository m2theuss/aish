# Spec Delta: ui-workspace-polish

## MODIFIED Requirements

### Requirement: Terminal zoom with shortcuts and visible hint
O sistema SHALL permitir aumentar, diminuir e restaurar o zoom (60% a 250%) por teclado (`Ctrl +`, `Ctrl -`, `Ctrl 0`), roda do mouse com `Ctrl` e pelo menu na barra superior, escalando toda a interface e exibindo apenas o percentual atual na barra superior em qualquer largura de janela.

#### Scenario: Limite máximo
- **WHEN** o usuário aciona o zoom acima do limite máximo
- **THEN** o nível permanece no máximo e o layout não quebra

#### Scenario: Redimensionamento remoto
- **WHEN** o zoom muda
- **THEN** o número de colunas/linhas é recalculado e enviado ao servidor

#### Scenario: Barra mostra só o nível
- **WHEN** o zoom está em 160%, em janela larga ou estreita
- **THEN** a barra mostra `160%` e nenhum texto de atalhos

#### Scenario: Menu de zoom
- **WHEN** o usuário clica no nível e depois no botão mais, no botão menos e na opção de 100%
- **THEN** o zoom sobe 10%, desce 10% e volta a 100%, e o nível na barra acompanha

#### Scenario: Fechar o menu
- **WHEN** o menu está aberto e o usuário clica fora dele
- **THEN** o menu fecha sem mudar o zoom

#### Scenario: Atalhos continuam
- **WHEN** o usuário usa Ctrl +, Ctrl -, Ctrl 0 ou Ctrl com a roda
- **THEN** o zoom muda como antes e o nível na barra acompanha

## ADDED Requirements

### Requirement: Top-bar zoom menu and terminal grid recalculation
Clicar no indicador percentual de zoom na barra superior SHALL abrir um menu compacto com controles de diminuir, aumentar e restaurar `100%` (fechando ao clicar fora), e qualquer alteração de zoom SHALL recalcular colunas e linhas do terminal notificando o PTY ativo.

#### Scenario: Menu altera zoom e notifica PTY
- **WHEN** o usuário ajusta o zoom pelo menu da barra superior
- **THEN** a interface inteira acompanha a nova escala e o PTY recebe as novas dimensões de grade
