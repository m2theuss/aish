# Spec Delta

## MODIFIED Requirements

### Requirement: Mouse wheel scrolls the scrollback
Com o ponteiro sobre o terminal, a roda do mouse SHALL rolar o histórico da tela em foco (shell SSH ou agente), para cima e para baixo, limitada ao tamanho do histórico, nos dois sistemas operacionais. Cada evento de roda vertical SHALL rolar exatamente a quantidade de linhas por giro configurada (1 por padrão), qualquer que seja o tamanho do delta informado pelo sistema.

#### Scenario: Resposta longa
- **WHEN** uma saída longa já passou do topo da tela e o usuário gira a roda para cima
- **THEN** linhas anteriores ficam visíveis e a barra de rolagem acompanha a posição

#### Scenario: Limites
- **WHEN** o usuário rola além do início do histórico ou além do fim
- **THEN** a posição permanece no limite, sem erro e sem saltos

#### Scenario: Valor configurado
- **WHEN** as linhas por giro estão em 5, o histórico do shell tem 400 linhas, a visão está no fim e o usuário gira a roda para cima três vezes
- **THEN** a visão fica 15 linhas acima do fim

#### Scenario: Padrão
- **WHEN** nenhuma preferência foi salva e o usuário gira a roda para cima uma vez
- **THEN** a visão sobe exatamente 1 linha, como antes desta mudança

#### Scenario: Agente em tela normal
- **WHEN** as linhas por giro estão em 4, um agente com tela normal está em primeiro plano com histórico longo e o usuário gira a roda para cima uma vez
- **THEN** o histórico do agente sobe 4 linhas e o do shell permanece onde estava

## ADDED Requirements

### Requirement: Lines per wheel notch is limited to 1..10
A quantidade de linhas por giro da roda SHALL ser um inteiro entre 1 e 10, inclusive. Nenhuma ação da interface SHALL levar o valor para fora dessa faixa.

#### Scenario: Acima do máximo
- **WHEN** o valor é 10 e o usuário aciona o aumento
- **THEN** o valor continua 10

#### Scenario: Abaixo do mínimo
- **WHEN** o valor é 1 e o usuário aciona a diminuição
- **THEN** o valor continua 1

### Requirement: Wheel step control in the top bar
A barra superior SHALL mostrar, à direita, entre o nível de zoom e o botão "Sobre", um botão com o valor atual no formato `↕ N`. Clicar nele SHALL abrir um popup com um botão de diminuir, o valor e um botão de aumentar; cada clique SHALL mudar o valor em 1 na hora, e o popup SHALL continuar aberto para ajustes repetidos.

#### Scenario: Abrir e ajustar
- **WHEN** o valor é 1, o usuário clica em `↕ 1` e clica duas vezes no botão de aumentar
- **THEN** o popup mostra 3, a barra mostra `↕ 3` e o próximo giro da roda rola 3 linhas

#### Scenario: Ordem na barra
- **WHEN** a janela é aberta
- **THEN** os controles à direita aparecem na ordem: nível de zoom, `↕ N`, "Sobre", seletor de idioma

### Requirement: Wheel step popup closes on outside click or Esc
O popup das linhas por giro SHALL fechar ao clicar fora dele ou ao pressionar `Esc`, sem alterar o valor. Depois de fechar, o teclado SHALL voltar ao terminal da aba ativa, e o `Esc` que fechou o popup SHALL NOT ser enviado ao shell nem ao agente.

#### Scenario: Clique fora
- **WHEN** o popup está aberto com valor 6 e o usuário clica fora dele
- **THEN** o popup fecha e o valor continua 6

#### Scenario: Esc
- **WHEN** o popup está aberto e o usuário pressiona `Esc`
- **THEN** o popup fecha, nenhum byte é enviado ao programa em foco e a próxima tecla digitada vai para o terminal

### Requirement: Wheel step popup stays inside the window
O popup SHALL ficar inteiramente dentro da janela em qualquer tamanho a partir do tamanho mínimo e em qualquer nível de zoom suportado.

#### Scenario: Janela mínima com zoom máximo
- **WHEN** a janela está no tamanho mínimo, o zoom está em 250% e o usuário abre o popup
- **THEN** o popup aparece abaixo da barra superior, sem sair da janela

### Requirement: Lines per wheel notch is saved and restored
Quando o valor muda, o aish SHALL salvá-lo como inteiro no campo `wheelLines` do `settings.json` da pasta de configuração, mantendo os outros campos, fora do desenho da interface e agrupando mudanças rápidas; um valor pendente SHALL ser gravado ao fechar o app. Ao abrir, o valor SHALL ser restaurado; arquivo ausente, corrompido, sem o campo ou valor que não seja inteiro entre 1 e 10 SHALL resultar em 1, sem erro visível.

#### Scenario: Salvar e restaurar
- **WHEN** o usuário muda o valor para 7 e reabre o app
- **THEN** o `settings.json` tem `"wheelLines": 7` e a barra mostra `↕ 7`

#### Scenario: Outros campos preservados
- **WHEN** o `settings.json` tem `zoom` e idioma salvos e o usuário muda as linhas por giro
- **THEN** o arquivo mantém `zoom` e idioma e ganha `wheelLines`

#### Scenario: Valor inválido
- **WHEN** o campo `wheelLines` é 0, 11, negativo, decimal ou `"abc"`
- **THEN** o valor inicial é 1 e o zoom salvo continua sendo lido

### Requirement: Full screen agents keep one wheel step per event
Quando o agente em primeiro plano usa o buffer alternativo, cada evento de roda SHALL continuar sendo enviado a ele como um único relatório de roda, ou uma única seta quando ele não pediu o mouse, qualquer que seja o valor de linhas por giro.

#### Scenario: Claude Code em tela cheia
- **WHEN** as linhas por giro estão em 10, um agente em tela alternativa que pediu o mouse está em primeiro plano e o usuário gira a roda para cima uma vez
- **THEN** o agente recebe exatamente um relatório de roda para cima e o histórico do shell não se move

#### Scenario: Agente sem mouse
- **WHEN** as linhas por giro estão em 10, um agente em tela alternativa sem modo de mouse está em primeiro plano e o usuário gira a roda para cima uma vez
- **THEN** o agente recebe exatamente uma seta para cima
