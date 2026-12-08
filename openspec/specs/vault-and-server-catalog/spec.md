# vault-and-server-catalog Specification

## Purpose

Gerencia o carregamento direto do catálogo local de servidores na abertura da aplicação, o armazenamento isolado de segredos SSH no cofre nativo do sistema operacional e o fluxo rápido de seleção e cadastro de servidores.

## Requirements

### Requirement: Direct workspace launch without PIN gate
The system SHALL open directly into the main workspace on launch, loading the local server metadata catalog immediately (or initializing an empty catalog when none exists yet) without prompting for a master PIN or password.

#### Scenario: Launching with or without an existing catalog
- **WHEN** the user starts the application
- **THEN** the system loads any saved server metadata directly from disk (or starts with an empty list on first run) and displays the main workspace immediately

### Requirement: OS native keyring secret storage
The system MUST store SSH passwords, private keys, and key passphrases exclusively in the operating system's native credential vault and MUST NOT persist plaintext or reversible secrets inside the local catalog file.

#### Scenario: Saving a new server credential
- **WHEN** the user saves a server configured with an SSH password or private key
- **THEN** the system stores the secret in the OS native vault under an opaque credential reference and writes only the reference identifier to the local metadata catalog

### Requirement: Server catalog management and filtering
The system SHALL allow creating, editing, deleting, and filtering saved server entries containing name, color indicator, IP or host, port, username, and authentication method.

#### Scenario: Filtering servers in the sidebar
- **WHEN** the user types text into the sidebar filter input
- **THEN** the server list narrows immediately to entries matching the typed name, host, or username

### Requirement: Two-click session launch
The system SHALL open a new tab and initiate an SSH connection immediately when the user double-clicks a saved server entry.

#### Scenario: Double-clicking a saved server
- **WHEN** the user double-clicks a server in the sidebar list
- **THEN** the system creates a tab labeled with the server's name and color indicator and starts connecting using its stored credentials

### Requirement: System keys authentication method
O formulário de servidor SHALL oferecer os métodos "Senha" e "Chaves do sistema". "Chaves do sistema" SHALL salvar apenas metadados no catálogo, sem entrada no cofre. Entradas `private_key` já existentes SHALL continuar funcionando.

#### Scenario: Cadastro sem segredo
- **WHEN** o usuário salva um servidor com "Chaves do sistema" 
- **THEN** `servers.json` não contém segredo e nenhuma credencial é criada no cofre

### Requirement: Optional key file path in server form
Com o método "Chaves do sistema", o formulário de servidor SHALL oferecer um campo opcional de arquivo de chave privada. O sistema SHALL salvar apenas o caminho em `servers.json`, nunca o conteúdo da chave, e o formulário SHALL NOT conter placeholders com caminhos de Windows nem campo de caminho para o método "Senha".

#### Scenario: Formulário de novo servidor
- **WHEN** o formulário é aberto com "Chaves do sistema" em qualquer idioma
- **THEN** existe o campo opcional de arquivo de chave, vazio por padrão, sem caminho de Windows no placeholder

#### Scenario: Chave informada
- **WHEN** o usuário informa um arquivo de chave e salva
- **THEN** `servers.json` guarda somente o caminho e a chave é tentada antes das chaves padrão ao conectar

### Requirement: Credential cleanup on server deletion
Ao excluir um servidor, o sistema SHALL remover do cofre a credencial referenciada, se existir, e SHALL tolerar referência já ausente.

#### Scenario: Exclusão com credencial ausente
- **WHEN** o servidor excluído referencia uma credencial que não existe mais no cofre
- **THEN** a exclusão do catálogo conclui sem erro
