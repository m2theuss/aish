# agent-session-management Specification

## Purpose

Define como uma aba mantém várias sessões de agente locais sobre a mesma conexão SSH, permitindo suspender, retomar e encerrar cada uma sem derrubar a conexão nem o contexto do agente.

## Requirements

### Requirement: Suspend an agent without closing the connection
Enquanto um agente está em primeiro plano, a barra da aba SHALL oferecer "Suspender". Suspender SHALL pausar a atividade do agente, devolver o terminal da aba ao shell SSH e preservar a conexão SSH, o processo do agente e o seu contexto de tela.

#### Scenario: Suspender e usar o shell
- **WHEN** o usuário suspende o agente `claude` e executa `ls` no shell
- **THEN** o comando roda no SSH, a conexão permanece e o agente continua listado como suspenso

#### Scenario: Suspender e abrir outro agente
- **WHEN** o usuário suspende `claude` e inicia `@gemini`
- **THEN** ambos existem na lista de sessões da aba, com `gemini` em primeiro plano

### Requirement: Agent sessions panel per tab
Cada aba SHALL mostrar, em local fixo e visível, as sessões de agente abertas naquela conexão com nome, estado (ativa, suspensa) e ações Retomar e Encerrar, por meio do seletor de sessões no canto da aba. Sessões de abas diferentes SHALL ser independentes.

#### Scenario: Retomar
- **WHEN** o usuário aciona Retomar em uma sessão suspensa
- **THEN** a tela do agente é restaurada com o conteúdo anterior e a entrada passa a ir para ele

#### Scenario: Encerrar
- **WHEN** o usuário aciona Encerrar em uma sessão
- **THEN** o processo é finalizado, a sessão sai da lista e, se estava em primeiro plano, o terminal volta ao shell SSH

### Requirement: Cleanup on tab or connection close
Ao fechar a aba, todas as sessões de agente (ativas e suspensas) SHALL ser encerradas e seus recursos efêmeros liberados. Uma queda da conexão SSH SHALL manter as sessões locais até o usuário encerrá-las ou fechar a aba, sem acesso remoto até a reconexão.

#### Scenario: Fechar a aba
- **WHEN** a aba com duas sessões de agente é fechada
- **THEN** nenhum processo de agente local permanece
