# Spec Delta

## ADDED Requirements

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
