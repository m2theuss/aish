# ui-localization Specification

## Purpose

Define os idiomas suportados pela interface do aish, a troca de idioma em tempo de execução e a persistência da preferência, sem depender de rede.

## Requirements

### Requirement: Supported languages and default selection
O sistema SHALL oferecer a interface em inglês (`en`) e português do Brasil (`pt-BR`). Na primeira execução, SHALL usar o idioma do sistema quando suportado e, caso contrário, inglês.

#### Scenario: Primeira execução em sistema pt-BR
- **WHEN** o aish abre sem preferência salva e o locale do sistema é `pt_BR`
- **THEN** todos os textos da interface aparecem em português (Brasil)

#### Scenario: Locale não suportado
- **WHEN** o aish abre sem preferência salva e o locale do sistema é `fr_FR`
- **THEN** a interface aparece em inglês

### Requirement: Language selector in the top bar
A barra superior SHALL conter um seletor de idioma que aplica a troca imediatamente, sem reiniciar o aplicativo nem encerrar sessões abertas.

#### Scenario: Troca com sessões abertas
- **WHEN** o usuário altera o idioma de português para inglês com abas conectadas
- **THEN** rótulos, dicas, modais e mensagens de erro passam a inglês e as sessões continuam ativas

### Requirement: Persisted language preference
O sistema SHALL persistir a escolha de idioma na configuração local (sem segredos) e restaurá-la na próxima abertura.

#### Scenario: Reabertura
- **WHEN** o usuário escolhe inglês e reabre o aish
- **THEN** a interface abre em inglês

### Requirement: Complete catalogs with safe fallback
Toda chave de texto SHALL existir nos dois idiomas. Se uma tradução faltar, o sistema SHALL exibir o texto em inglês em vez de uma chave vazia ou crua.

#### Scenario: Chave ausente
- **WHEN** uma chave não possui tradução em `pt-BR`
- **THEN** o texto em inglês é exibido e a ausência é detectada pelos testes automatizados
