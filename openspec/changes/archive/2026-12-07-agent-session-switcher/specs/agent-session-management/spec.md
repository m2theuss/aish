# Spec Delta

## MODIFIED Requirements

### Requirement: Agent sessions panel per tab
Cada aba SHALL mostrar, em local fixo e visível, as sessões de agente abertas naquela conexão com nome, estado (ativa, suspensa) e ações Retomar e Encerrar, por meio do seletor de sessões no canto da aba. Sessões de abas diferentes SHALL ser independentes.

#### Scenario: Retomar
- **WHEN** o usuário aciona Retomar em uma sessão suspensa
- **THEN** a tela do agente é restaurada com o conteúdo anterior e a entrada passa a ir para ele

#### Scenario: Encerrar
- **WHEN** o usuário aciona Encerrar em uma sessão
- **THEN** o processo é finalizado, a sessão sai da lista e, se estava em primeiro plano, o terminal volta ao shell SSH
