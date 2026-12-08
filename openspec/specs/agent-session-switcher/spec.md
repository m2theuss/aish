# agent-session-switcher Specification

## Purpose

Define o seletor de sessões de agente no canto da aba, que lista as sessões da conexão SSH com nome, estado e cor, e permite retomar e encerrar cada uma sem uma barra fixa.

## Requirements

### Requirement: Session selector in the tab corner
Cada aba SHALL oferecer, no canto da barra da sessão, um seletor que lista todas as sessões de agente abertas na mesma conexão SSH. A aba SHALL NOT mostrar a barra horizontal de agentes. Sem sessões, o seletor SHALL ficar oculto. O seletor SHALL listar apenas as sessões da própria aba.

#### Scenario: Uma, duas e três sessões
- **WHEN** a aba tem uma, duas ou três sessões de agente
- **THEN** o seletor lista exatamente essas sessões, na ordem de criação, e nenhuma linha extra de agentes aparece acima do terminal

#### Scenario: Sem sessões
- **WHEN** a aba não tem sessões de agente
- **THEN** o seletor não é exibido

### Requirement: Session name, state and color
Cada item SHALL mostrar o nome da sessão, o estado e uma cor própria da sessão. Estado ativo SHALL aparecer em verde e estado suspenso em amarelo, também com o texto do estado. A cor da sessão SHALL permanecer a mesma durante a vida da sessão.

#### Scenario: Estado suspenso
- **WHEN** uma sessão é suspensa
- **THEN** o item dela passa a mostrar o estado suspenso em amarelo e a sessão em primeiro plano continua em verde

### Requirement: Hover actions
Ao passar o mouse sobre um item, o indicador de estado SHALL ser substituído pelas ações Retomar e Encerrar, e clicar em uma delas SHALL agir sobre aquela sessão sem exigir outro passo. Em uma sessão ativa, Retomar SHALL ser substituída por Suspender, de modo que suspender continue possível pela interface. Ao tirar o mouse, o indicador de estado SHALL voltar.

#### Scenario: Retomar pelo item
- **WHEN** o usuário passa o mouse sobre uma sessão suspensa e clica em Retomar
- **THEN** a sessão volta ao primeiro plano com a tela anterior e o usuário vê o indicador ativo em verde

#### Scenario: Suspender pelo item
- **WHEN** o usuário passa o mouse sobre a sessão ativa e clica em Suspender
- **THEN** a sessão é suspensa, o terminal volta ao shell SSH e o item passa a mostrar o estado suspenso em amarelo

#### Scenario: Encerrar pelo item
- **WHEN** o usuário passa o mouse sobre qualquer sessão e clica em Encerrar
- **THEN** o processo é finalizado e o item sai da lista

### Requirement: Scrollable list and name truncation
Quando as sessões não couberem na altura disponível, a lista SHALL rolar na vertical e SHALL NOT cortar itens. Quando o nome não couber na largura do item, ele SHALL terminar em reticências e o nome completo SHALL aparecer em uma dica ao passar o mouse sobre o item.

#### Scenario: Muitas sessões
- **WHEN** há mais sessões do que cabem na lista
- **THEN** a lista rola na vertical com a roda do mouse e todas as sessões ficam alcançáveis

#### Scenario: Nome longo
- **WHEN** o nome de uma sessão não cabe na largura do item
- **THEN** o item mostra o início do nome com reticências e a dica mostra o nome completo

### Requirement: New sessions are always listed
Uma sessão nova SHALL aparecer na lista imediatamente, mesmo quando outras sessões estão suspensas, e SHALL ficar visível na lista, rolando até ela se necessário.

#### Scenario: Nova sessão com outras suspensas
- **WHEN** o usuário suspende `claude` e inicia `@gemini`
- **THEN** a lista mostra `claude` suspenso e `gemini` ativo

### Requirement: Existing session behavior and modes unchanged
Suspender, retomar e encerrar SHALL manter o comportamento existente, sem perder nenhuma das três ações. O modo leitura e edição, o gatilho `@`, as sessões SSH, a ponte MCP e a rolagem do terminal SHALL permanecer inalterados.

#### Scenario: Suspender continua igual
- **WHEN** o usuário suspende o agente em primeiro plano
- **THEN** o terminal volta ao shell SSH, a conexão permanece e a sessão aparece suspensa no seletor

### Requirement: Unique default session names per connection
Ao abrir um agente, a sessão SHALL receber como nome padrão o nome do agente. Se esse nome já estiver em uso por outra sessão da mesma conexão (sem diferenciar maiúsculas e minúsculas), o nome padrão SHALL receber um sufixo numérico com o menor número livre: `agy`, `agy 1`, `agy 2`. Sessões de conexões diferentes SHALL ser independentes. O nome do agente usado para configurar e continuar a conversa SHALL permanecer o do perfil.

#### Scenario: Segunda e terceira sessão do mesmo agente
- **WHEN** o usuário abre `agy` três vezes na mesma conexão
- **THEN** as sessões se chamam `agy`, `agy 1` e `agy 2`

#### Scenario: Número liberado
- **WHEN** `agy 1` é encerrada e o usuário abre `agy` de novo
- **THEN** a nova sessão se chama `agy 1`

### Requirement: Rename a session by double click
Um duplo clique no nome de uma sessão, na lista do seletor ou no rótulo da sessão em primeiro plano na barra da sessão, SHALL abrir um campo de renomear com o nome atual selecionado. Enter SHALL confirmar o novo nome e Esc SHALL cancelar, sem fechar nem suspender a sessão e sem alterar o nome. Clicar fora do campo SHALL cancelar. O novo nome SHALL aparecer na lista, na barra da sessão, na dica e no título da aba.

#### Scenario: Renomear pela lista
- **WHEN** o usuário dá duplo clique no nome de uma sessão na lista, digita `revisor` e pressiona Enter
- **THEN** a sessão passa a se chamar `revisor` em todos os lugares e continua no mesmo estado

#### Scenario: Cancelar com Esc
- **WHEN** o campo de renomear está aberto e o usuário pressiona Esc
- **THEN** o campo fecha, o nome não muda e a sessão continua aberta

#### Scenario: Renomear pela barra da sessão
- **WHEN** o usuário dá duplo clique no nome da sessão em primeiro plano na barra da sessão
- **THEN** o campo de renomear abre ali

### Requirement: Rename validation
O novo nome SHALL ser recusado, com uma mensagem, quando estiver vazio (ou só com espaços) ou quando já for usado por outra sessão da mesma conexão, sem diferenciar maiúsculas e minúsculas. Enquanto houver erro, o campo SHALL continuar aberto. Confirmar o nome atual da própria sessão SHALL ser aceito.

#### Scenario: Nome vazio
- **WHEN** o usuário apaga o nome e pressiona Enter
- **THEN** a mensagem de nome vazio aparece e o campo continua aberto

#### Scenario: Nome duplicado
- **WHEN** o usuário renomeia uma sessão para o nome de outra sessão da mesma conexão
- **THEN** a mensagem de nome em uso aparece, o nome não muda e o campo continua aberto

### Requirement: Session bar buttons share the same height
Na barra da sessão, o botão do seletor (`Agentes: N`) e o botão de modo (`Modo leitura` ou `Modo edição`) SHALL ter a mesma altura em pixels e o mesmo centro vertical, em qualquer zoom e com qualquer um dos dois modos. A mudança SHALL alterar apenas altura e alinhamento vertical: cor, texto, largura, indicador de estado e comportamento dos botões SHALL permanecer.

#### Scenario: Seletor ao lado do modo leitura
- **WHEN** a barra mostra `Agentes: 1` e `Modo leitura`
- **THEN** os dois botões têm a mesma altura e o mesmo centro vertical

#### Scenario: Seletor ao lado do modo edição
- **WHEN** o usuário alterna para `Modo edição` com `Agentes: 3` visível
- **THEN** os dois botões continuam com a mesma altura e o mesmo centro vertical

#### Scenario: Comportamento inalterado
- **WHEN** o usuário clica em cada botão
- **THEN** o seletor abre ou fecha a lista e o botão de modo alterna o modo, como antes
