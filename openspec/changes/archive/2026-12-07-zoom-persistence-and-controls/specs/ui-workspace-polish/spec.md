# Spec Delta

## MODIFIED Requirements

### Requirement: Terminal zoom with shortcuts and visible hint
O sistema SHALL permitir aumentar, diminuir e restaurar o zoom do terminal por atalho de teclado (Ctrl +, Ctrl -, Ctrl 0) e roda do mouse com Ctrl, mostrando apenas o nível atual (por exemplo `160%`) na barra superior, sem texto de atalhos e em qualquer largura de janela. Clicar no nível SHALL abrir um pequeno menu com os botões menos e mais e uma opção para voltar a 100%, que fecha ao clicar fora. O zoom SHALL escalar a interface inteira (abas, barra lateral, diálogos e terminal) de forma única para atalhos, roda e menu, SHALL ser limitado a uma faixa mínima e máxima que preserve o layout (60% a 250%), e o terminal SHALL recalcular colunas/linhas e notificar o PTY remoto.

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
