# terminal-scrollback-navigation Specification

## Purpose

Define como o histórico (scrollback) do terminal da aba é navegado com a roda do mouse no Windows e no Linux, sem interferir em aplicações de tela alternativa.

## Requirements

### Requirement: Mouse wheel scrolls the scrollback
Com o ponteiro sobre o terminal, a roda do mouse SHALL rolar o histórico da tela em foco (shell SSH ou agente), para cima e para baixo, limitada ao tamanho do histórico, nos dois sistemas operacionais.

#### Scenario: Resposta longa
- **WHEN** uma saída longa já passou do topo da tela e o usuário gira a roda para cima
- **THEN** linhas anteriores ficam visíveis e a barra de rolagem acompanha a posição

#### Scenario: Limites
- **WHEN** o usuário rola além do início do histórico ou além do fim
- **THEN** a posição permanece no limite, sem erro e sem saltos

### Requirement: No scrollback navigation on alternate screen
Enquanto a tela em foco usa o buffer alternativo (vim, htop, less), o aish SHALL NOT rolar o histórico do shell nem consumir a roda de forma que quebre a aplicação.

#### Scenario: Aplicação em tela alternativa
- **WHEN** `vim` está aberto e o usuário gira a roda
- **THEN** o histórico do shell não se move e nenhum conteúdo da aplicação é corrompido

### Requirement: Reading position is stable and returns to the end
Enquanto o usuário lê o histórico, saída nova SHALL NOT mover a linha que ele está lendo. Ao digitar, enviar um comando ou chegar ao fim com a roda, a visão SHALL voltar ao fim da saída e o histórico acumulado SHALL ser preservado.

#### Scenario: Saída chegando durante a leitura
- **WHEN** o usuário está rolado 40 linhas acima e chegam 10 linhas novas
- **THEN** o texto exibido não muda de linha e o histórico cresce

#### Scenario: Voltar ao fim
- **WHEN** o usuário digita uma tecla ou rola até o fim
- **THEN** a visão volta ao fim da saída e as linhas anteriores continuam acessíveis pela roda

### Requirement: Zoom wheel shortcut is unaffected
Ctrl com a roda SHALL continuar alterando o zoom e SHALL NOT rolar o histórico.

#### Scenario: Ctrl e roda
- **WHEN** o usuário gira a roda com Ctrl pressionado
- **THEN** o zoom muda e a posição do histórico permanece
