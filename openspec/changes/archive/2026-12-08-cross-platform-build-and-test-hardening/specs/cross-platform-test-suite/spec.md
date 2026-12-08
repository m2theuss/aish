# Spec Delta: cross-platform-test-suite

## Purpose

Garante que a análise estática (`go vet ./...`) e a suíte completa de testes (`go test -count=1 ./...`) compilem e passem de forma determinística tanto no Windows quanto no Linux, sem depender de display físico ou acesso à rede externa, incluindo validação dos recursos e utilitários de ícone em ambas as plataformas.

## ADDED Requirements

### Requirement: Vet and test suite compile and pass across Windows and Linux
Todos os pacotes do módulo SHALL compilar sem símbolos indefinidos e passar integralmente em `go vet ./...` e `go test -count=1 ./...` tanto no Windows (`CGO_ENABLED=0`) quanto no Linux (`CGO_ENABLED=1`), sem exigir servidor gráfico ativo ou acesso à internet.

#### Scenario: Verificação completa no Windows sem falhas
- **WHEN** `go vet ./...` e `go test -count=1 ./...` são executados no Windows com `CGO_ENABLED=0`
- **THEN** todos os pacotes compilam e finalizam com status de sucesso

#### Scenario: Verificação completa no Linux sem regressões
- **WHEN** `go vet ./...` e `go test -count=1 ./...` são executados no Linux com `CGO_ENABLED=1`
- **THEN** todos os pacotes, incluindo os testes exclusivos de Linux, compilam e passam sem falhas

### Requirement: Linux-only tests are isolated with build constraints
Testes que dependem exclusivamente de ferramentas ou convenções Linux (como geração/instalação de arquivos `.desktop` e ferramentas de área de transferência `xclip`/`wl-paste`) SHALL usar restrições de compilação `//go:build linux` para não executarem nem falharem no Windows, preservando sua execução integral no Linux.

#### Scenario: Testes de área de transferência Linux isolados no Windows
- **WHEN** a suíte de `internal/clipimage` é executada no Windows
- **THEN** os testes de `xclip`/`wl-paste` são excluídos pela build tag `linux` enquanto os testes portáveis e de DIB do Windows continuam sendo executados

#### Scenario: Testes de integrador desktop Linux isolados no Windows
- **WHEN** a suíte de `cmd/aish` é executada no Windows
- **THEN** o teste de instalação `.desktop` é isolado para `linux` e o comportamento esperado de `--install-desktop` fora do Linux permanece coberto por teste portável

### Requirement: Filesystem permission and PATH tests respect platform semantics
Testes que verificam escrita privada, falhas de gravação atômica ou manipulação da variável `PATH` SHALL respeitar as diferenças semânticas entre sistemas POSIX e Windows NTFS, usando `os.PathListSeparator` para listas de caminhos e asserções de permissão compatíveis com cada sistema operacional.

#### Scenario: Deduplicação de PATH portável entre Windows e Unix
- **WHEN** o teste de substituição e deduplicação de `PATH` em `internal/shellenv` é executado no Windows ou no Linux
- **THEN** os caminhos de entrada e o resultado esperado utilizam o separador nativo do sistema (`;` no Windows e `:` no Unix) e o teste passa em ambos

#### Scenario: Escrita atômica e privada validada em Unix e Windows
- **WHEN** os testes de persistência em `internal/config` e `internal/settings` são executados
- **THEN** verificam modo `0600`/`0700` e diretório somente-leitura no Unix, e verificam criação íntegra, ausência de arquivos temporários residuais e tratamento de falha de gravação de forma compatível com NTFS no Windows

### Requirement: Icon generation, embedding, and portable Linux icon payloads are automatically verified
Os fluxos de geração do recurso de ícone Windows (`.ico` -> `.syso` COFF e verificação pós-build do recurso no `.exe`) e a preparação do payload de ícone no Linux (decodificação ARGB `_NET_WM_ICON` em múltiplos tamanhos e sincronização idempotente de ícones `hicolor`/`.desktop`) SHALL possuir testes automatizados determinísticos executados sem display físico.

#### Scenario: Gerador Go puro de .syso produz recurso válido e verificável
- **WHEN** os testes geram um arquivo `.syso` a partir do ícone do projeto e validam a estrutura COFF `.rsrc` (`RT_ICON` e `RT_GROUP_ICON`)
- **THEN** o arquivo objeto gerado é aceito pelo linker Go e contém as entradas de ícone esperadas

#### Scenario: Validação pós-build do .exe no Windows confirma ícone embutido
- **WHEN** o script de build Windows verifica os executáveis gerados (`dist/aish-windows-amd64.exe` e `aish.exe`)
- **THEN** confirma via API Win32/inspeção PE que o recurso de ícone está presente no executável

#### Scenario: Payload ARGB X11 e auto-sync Linux testados sem display físico
- **WHEN** os testes unitários codificam a logo embutida para o formato `_NET_WM_ICON` e exercitam a sincronização idempotente em diretório temporário
- **THEN** os cabeçalhos largura/altura + pixels ARGB estão íntegros e arquivos `aish.desktop` já atualizados não são reescritos desnecessariamente

### Requirement: Critical runtime paths have deterministic unit and integration tests
Os fluxos críticos do aplicativo — incluindo layout de controles da barra de sessão, resolução de executáveis no `PATH`, fallback universal de perfis de agente, isolamento do workspace efêmero, ponte MCP com `SafetyGate` e roteamento de gatilho `@` — SHALL possuir testes automatizados determinísticos que rodam sem rede externa nem display físico.

#### Scenario: Helpers de teste de UI disponíveis sem dependência de shell Unix
- **WHEN** testes de UI que não executam comandos `/bin/sh` (como o alinhamento dos botões da barra de sessão) rodam no Windows
- **THEN** os helpers de aba conectada contra servidor SSH em memória compilam e executam localmente sem depender de `/bin/sh` nem de janela gráfica real

#### Scenario: Caminhos críticos validados offline
- **WHEN** a suíte completa roda em um ambiente isolado sem internet e sem servidor X11/Wayland
- **THEN** os testes unitários e de integração de perfis, workspace, `shellenv`, `mcpbridge` e `terminal` executam com resultados reproduzíveis
