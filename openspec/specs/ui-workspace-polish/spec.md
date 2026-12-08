# ui-workspace-polish Specification

## Purpose

Define identidade visual, rótulos de modo, zoom do terminal e ações do menu de contexto de servidores para uma interface consistente e profissional.

## Requirements

### Requirement: Logo in Windows and Linux builds
O aish SHALL exibir a logo como ícone do executável (Windows, via recurso embutido) e da janela e do lançador (Linux), além do diálogo Sobre e da tela inicial sem sessão.

#### Scenario: Build de Windows
- **WHEN** o binário Windows é gerado pelo procedimento documentado
- **THEN** o executável e a janela exibem a logo do aish

#### Scenario: Build de Linux
- **WHEN** o binário Linux é executado
- **THEN** a janela usa a logo como ícone

### Requirement: Centered server name in tab
O nome do servidor SHALL aparecer centralizado verticalmente ao lado do ícone de cor na aba, sem sobrepor o botão de fechar.

#### Scenario: Nome longo
- **WHEN** o nome excede a largura da aba
- **THEN** o texto é truncado com reticências e permanece alinhado ao ícone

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

### Requirement: Top-bar zoom menu and terminal grid recalculation
Clicar no indicador percentual de zoom na barra superior SHALL abrir um menu compacto com controles de diminuir, aumentar e restaurar `100%` (fechando ao clicar fora), e qualquer alteração de zoom SHALL recalcular colunas e linhas do terminal notificando o PTY ativo.

#### Scenario: Menu altera zoom e notifica PTY
- **WHEN** o usuário ajusta o zoom pelo menu da barra superior
- **THEN** a interface inteira acompanha a nova escala e o PTY recebe as novas dimensões de grade

### Requirement: Read and edit mode labels
O indicador de modo da aba SHALL usar os rótulos "Modo leitura" e "Modo edição" (traduzidos por idioma), sem o símbolo `°` ou outros marcadores, com cores distintas para cada modo. Modo leitura continua sendo o padrão.

#### Scenario: Alternância de modo
- **WHEN** o usuário alterna o modo da aba
- **THEN** o rótulo e a cor mudam entre "Modo leitura" e "Modo edição"

### Requirement: Professional naming and examples
A interface SHALL usar "Agente CLI" no lugar de "IA local" e exemplos profissionais, como "Production Web Server" no campo de nome do servidor.

#### Scenario: Formulário de servidor
- **WHEN** o formulário de novo servidor é aberto
- **THEN** o placeholder do nome não contém "prod nginx 01"

### Requirement: Server deletion from context menu
O menu de botão direito de um servidor SHALL oferecer "Editar" e "Excluir". "Excluir" SHALL exigir confirmação explícita e, ao confirmar, remover a entrada do catálogo e a credencial associada do cofre.

#### Scenario: Confirmação
- **WHEN** o usuário escolhe "Excluir" e confirma
- **THEN** o servidor e sua credencial são removidos

#### Scenario: Cancelamento
- **WHEN** o usuário cancela a confirmação
- **THEN** nada é removido
