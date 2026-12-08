# terminal-paste Specification

## Purpose

Define como o texto da área de transferência é colado no shell SSH e nos agentes locais por clique direito ou Ctrl+Shift+V, respeitando a colagem entre colchetes do programa em foco.

## Requirements

### Requirement: Paste by single right click or Ctrl+Shift+V
Sem seleção ativa, um clique do botão direito sobre o terminal e o atalho Ctrl+Shift+V SHALL colar a área de transferência na tela em foco, shell ou agente. Com seleção ativa, o clique direito SHALL continuar copiando a seleção.

#### Scenario: Colar em um agente
- **WHEN** um agente está em foco, não há seleção e o usuário clica com o botão direito
- **THEN** o texto da área de transferência é inserido no prompt do agente

#### Scenario: Colar com atalho
- **WHEN** o usuário pressiona Ctrl+Shift+V no shell
- **THEN** o texto é inserido na linha de comando sem ser executado

### Requirement: Bracketed paste when the program enabled it
Quando o programa em foco habilitou a colagem entre colchetes (modo 2004), o aish SHALL enviar o texto entre os marcadores de início e fim, e quebras de linha SHALL NOT submeter o prompt. Sem o modo habilitado, o texto SHALL ser enviado como hoje.

#### Scenario: Texto de várias linhas em um agente
- **WHEN** o agente habilitou o modo 2004 e o usuário cola três linhas
- **THEN** o agente recebe o bloco entre os marcadores e nada é enviado antes de o usuário confirmar

#### Scenario: Programa sem o modo
- **WHEN** o shell não habilitou o modo 2004
- **THEN** o texto é enviado sem marcadores

### Requirement: Paste does not interfere with the @ trigger
Colar SHALL NOT alterar as regras do gatilho `@` na composição, nem as regras de segurança do modo leitura e edição.

#### Scenario: Colar na composição
- **WHEN** a barra de composição do `@` está ativa e o usuário cola
- **THEN** o comportamento atual da composição é mantido
