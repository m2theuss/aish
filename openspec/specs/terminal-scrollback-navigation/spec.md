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

### Requirement: Dragging a selection past the edge scrolls the history
Com o botão esquerdo pressionado após iniciar uma seleção, levar o ponteiro acima da primeira linha de texto ou abaixo da última SHALL rolar o histórico da tela em foco (shell ou agente) nessa direção e estender a seleção até a linha que entra na tela, no Windows e no Linux. A rolagem SHALL continuar com o ponteiro parado fora da área.

#### Scenario: Arrastar para cima copia além da tela
- **WHEN** o histórico tem 400 linhas, o usuário inicia a seleção numa linha visível e arrasta o ponteiro para acima da área do terminal até a visão rolar 100 linhas, e então copia
- **THEN** o texto copiado começa numa linha que estava fora da tela quando o arraste começou e termina na linha onde ele começou

#### Scenario: Ponteiro parado fora da área
- **WHEN** o usuário segura o botão com o ponteiro parado acima da área do terminal
- **THEN** a visão continua rolando para cima sem precisar mover o ponteiro

#### Scenario: Arrastar para baixo volta ao fim
- **WHEN** a visão está rolada para cima, o usuário inicia a seleção e arrasta o ponteiro para abaixo da última linha
- **THEN** a visão rola em direção ao fim da saída e a seleção se estende até a última linha visível

#### Scenario: Agente em primeiro plano
- **WHEN** um agente com tela normal está em primeiro plano e o usuário arrasta a seleção para fora da área
- **THEN** o histórico do agente rola e o do shell permanece onde estava

### Requirement: Autoscroll speed depends on distance, not on frame rate
A velocidade da rolagem automática SHALL crescer com a distância entre o ponteiro e a borda da área de texto e SHALL ter um limite máximo. Ela SHALL depender apenas do tempo decorrido, e não do número de quadros desenhados nem da chegada de saída nova.

#### Scenario: Mais longe, mais rápido
- **WHEN** o ponteiro fica uma linha acima da área durante um segundo e, depois, cinco linhas acima durante um segundo
- **THEN** no segundo intervalo a visão rola mais linhas que no primeiro, sem ultrapassar o limite máximo

#### Scenario: Saída chegando durante o arraste
- **WHEN** o ponteiro está parado fora da área e o programa em foco escreve muitas linhas, gerando quadros extras
- **THEN** a quantidade de linhas roladas por segundo não aumenta por causa desses quadros

### Requirement: Autoscroll stops on release, on return and at the limits
A rolagem automática SHALL parar quando o botão for solto ou o arraste for cancelado, quando o ponteiro voltar para dentro da área de texto, e no limite do histórico. No limite, a visão SHALL permanecer no início (ou no fim) do histórico, sem erro e sem saltos, e a seleção SHALL ser mantida.

#### Scenario: Soltar o botão
- **WHEN** o usuário solta o botão com o ponteiro fora da área
- **THEN** a visão para de rolar, a seleção permanece e pode ser copiada

#### Scenario: Início do histórico
- **WHEN** a rolagem automática para cima chega à linha mais antiga guardada
- **THEN** a visão fica nessa linha e a seleção inclui a linha mais antiga

#### Scenario: Ponteiro volta para dentro
- **WHEN** durante a rolagem automática o ponteiro volta para dentro da área de texto
- **THEN** a visão para de rolar e a seleção acompanha o ponteiro como no arraste normal

### Requirement: Wheel during a drag extends the selection
Girar a roda do mouse enquanto o botão esquerdo está pressionado numa seleção SHALL rolar o histórico como hoje e SHALL estender a seleção até a célula sob o ponteiro na nova posição, sem esperar outro movimento do ponteiro.

#### Scenario: Roda com o botão pressionado
- **WHEN** o usuário inicia a seleção, mantém o botão pressionado e gira a roda para cima três vezes sem mover o ponteiro
- **THEN** a seleção passa a incluir as linhas que entraram na tela

### Requirement: No autoscroll on the alternate screen
Enquanto a tela em foco usa o buffer alternativo, arrastar a seleção para fora da área SHALL NOT rolar nenhum histórico nem enviar nada ao programa; a seleção SHALL ficar limitada às linhas visíveis.

#### Scenario: vim aberto
- **WHEN** `vim` está aberto e o usuário arrasta a seleção para acima da área do terminal
- **THEN** nenhum histórico rola, nada é enviado ao programa e a seleção vai até a primeira linha visível

### Requirement: Selection stays on the same text when the history drops lines
Uma seleção SHALL continuar marcando o mesmo texto quando saída nova chega, inclusive com o histórico cheio, em que as linhas mais antigas são descartadas. Se parte das linhas selecionadas for descartada, a seleção SHALL começar na linha mais antiga guardada; se todas forem descartadas, a seleção SHALL ser desfeita.

#### Scenario: Histórico cheio e saída nova
- **WHEN** o histórico de um agente está cheio (2000 linhas), o usuário seleciona três linhas no meio dele e chegam 200 linhas novas
- **THEN** o texto copiado é o mesmo das três linhas selecionadas antes da saída nova

#### Scenario: Linhas selecionadas descartadas
- **WHEN** uma seleção cobre apenas linhas que saem do histórico porque chegou saída nova suficiente
- **THEN** não há seleção ativa e copiar não envia texto à área de transferência

### Requirement: Ctrl+Shift+A is unchanged
Esta navegação com seleção SHALL NOT mudar o efeito de `Ctrl+Shift+A`, que continua enviando o mesmo controle que `Ctrl+A` ao shell ou ao agente em foco.

#### Scenario: Ctrl+Shift+A no shell
- **WHEN** o usuário pressiona `Ctrl+Shift+A` com o terminal em foco
- **THEN** o byte `0x01` é enviado ao programa em foco e nenhuma seleção é criada
