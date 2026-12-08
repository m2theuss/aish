# ui-text-conventions Specification

## Purpose

Define convenções para os textos fixos mostrados ao usuário, garantindo tradução completa, exemplos neutros e ausência de travessões.

## Requirements

### Requirement: Trigger hint localized and tool neutral
A dica do gatilho `@` na barra de composição e as mensagens que o aish escreve no terminal (cabeçalho, rodapé e erros do agente) SHALL vir do catálogo de traduções e seguir o idioma selecionado, em inglês e português (Brasil). Os exemplos SHALL usar placeholders genéricos, como `@<agente> <o que você quer fazer>` e `@<nome do agente> <faça X>`, sem citar nenhuma IA, ferramenta ou serviço específico.

#### Scenario: Interface em inglês
- **WHEN** o idioma é inglês e o usuário digita `@`
- **THEN** a dica aparece em inglês com `@<agent> <what you want to do>`

#### Scenario: Interface em português
- **WHEN** o idioma é português (Brasil) e o usuário digita `@`
- **THEN** a dica aparece em português com `@<agente> <o que você quer fazer>`

#### Scenario: Troca de idioma com composição aberta
- **WHEN** o idioma muda enquanto a composição está aberta
- **THEN** a dica é redesenhada no novo idioma

### Requirement: No dashes in fixed interface text
Nenhum texto fixo da interface (rótulos, dicas, placeholders, exemplos, mensagens) SHALL conter hífen, meia-risca ou travessão (`-`, `–`, `—`). O exemplo de nome de servidor SHALL ser "Ex: Servidor Web Produção" (pt-BR) e "e.g. Production Web Server" (en). Dados do usuário e saída do terminal remoto não são alterados.

#### Scenario: Placeholder de nome
- **WHEN** o formulário de servidor é aberto
- **THEN** o exemplo exibido não contém nenhum desses caracteres

#### Scenario: Varredura dos catálogos
- **WHEN** os testes percorrem todos os textos dos catálogos
- **THEN** nenhum valor contém `-`, `–` ou `—`
