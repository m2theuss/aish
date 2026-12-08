## 1. Gatilho `@` e agente sem prompt

- [x] 1.1 Reproduzir em teste automatizado o defeito de `@` após "Parar" (sessão com PTY fake cujo `Read` não retorna EOF) e registrar a causa; verificar com teste que falha antes da correção.
- [x] 1.2 Garantir saída do modo agente em tempo limitado (watcher de `Done()`) e restaurar o roteador após parar/terminar; verificar com teste de que `@` volta a abrir a composição na mesma sessão.
- [x] 1.3 Aceitar `@agente` sem prompt em `ParseAtCommand` e manter `@`/`@ ` inválidos; verificar com testes de `ParseAtCommand` e do roteador (atualizar testes que esperavam rejeição).
- [x] 1.4 Omitir `{{prompt}}` vazio (e flag de prompt imediatamente anterior) em `Resolve` para todos os perfis embutidos; verificar com teste de tabela dos argumentos resultantes por perfil.
- [x] 1.5 Exibir lista de agentes configurados na barra de composição para `@` e prefixos, com Tab para completar; verificar com teste do filtro de sugestões.

- [x] 1.6 Tratar Ctrl+C em modo agente (envio ao PTY, segundo Ctrl+C em 2 s interrompe e encerra, retorno ao shell com prompt); verificar com teste usando processo que ignora SIGINT e processo já encerrado.

## 2. Sessões de agente (suspender/retomar)

- [x] 2.1 Criar `AgentSession` com engine próprio e refatorar `TabSession` para lista de agentes e primeiro plano, mantendo o fluxo de um agente funcionando; verificar com os testes existentes de sessão e novo teste de início/encerramento.
- [x] 2.2 Implementar Suspender (desanexar; `SIGSTOP` em Unix) e Retomar (`SIGCONT`, restaurar tela), com roteador atualizado; verificar com teste usando processo `sleep`/script que confirma estado parado e retomado.
- [x] 2.3 Implementar Encerrar por sessão e limpeza total ao fechar a aba (matar grupo, fechar ponte, remover workspace); verificar com teste de ausência de processos remanescentes.
- [x] 2.4 Desenhar botão "Suspender" e painel de sessões da aba com Retomar/Encerrar; verificar com teste de estado da UI e conferência manual.
- [x] 2.5 Confirmar que modo leitura/edição, allowlist, TOFU e a ponte MCP permanecem inalterados; verificar executando `go test ./internal/mcpbridge ./internal/sshx` sem mudanças nesses pacotes.

## 3. Resolução de PATH

- [x] 3.1 Criar `internal/shellenv` (PATH do shell de login com timeout e cache, diretórios comuns, `LookPath`, `NotFoundError`); verificar com testes de PATH ampliado, timeout e ausência.
- [x] 3.2 Usar o caminho resolvido e o PATH ampliado em `launchAgent` e exibir mensagem i18n com nome do executável e sugestão de instalação; verificar com teste simulando PATH vazio e executável em `~/.local/bin` temporário.

## 4. Interface e glifos

- [x] 4.1 Alinhar vertical e horizontalmente quadrado de cor, nome e sufixo na aba, respeitando o indicador inferior; verificar com teste de métricas de layout e conferência visual.
- [x] 4.2 Exibir a logo na barra superior e definir o identificador de aplicativo `aish`; adicionar `StartupWMClass` ao `.desktop` e `--install-desktop` opcional; verificar com build Linux e abertura da janela.
- [x] 4.3 Adicionar fonte de símbolos como fallback no shaper e testar cobertura de box drawing, setas e `>`; verificar com teste que consulta o shaper por glifos ausentes e comparação de texto ASCII inalterado.
- [x] 4.4 Garantir que glifos ainda ausentes não deslocam a grade do terminal; verificar com teste de largura de célula.

## 5. Textos e documentação

- [x] 5.0 Mover a dica do `@`, o cabeçalho e rodapé do agente e demais mensagens fixas do terminal para `internal/i18n` com exemplos genéricos (`@<agente> <o que você quer fazer>`); verificar com testes da dica em inglês e português e teste de que nenhum exemplo cita IA ou ferramenta específica (agy, claude, gemini, codex, opencode, nginx).
- [x] 5.01 Remover `-`, `–` e `—` de todos os textos fixos dos catálogos (ex.: "Ex: Servidor Web Produção", dica de zoom, "SSH agent"); verificar com teste que varre todos os valores de en e pt-BR e com revisão de `modals.go` e `app.go` por literais restantes.

- [x] 5.1 Adicionar chaves en/pt-BR para Suspender, Retomar, Encerrar, painel de sessões e erro de executável; verificar com o teste de paridade do `i18n`.
- [x] 5.2 Atualizar `README.md`, `README.pt-BR.md` e `docs/` (EN e PT-BR) com `@agente` sem prompt, suspender/retomar, resolução de PATH, logo/`.desktop` e fallback de glifos; verificar por revisão e links.
- [x] 5.3 Rodar `go vet ./...`, `go build ./...` e `go test -count=1 -timeout 90s ./...` e registrar falhas pré-existentes; verificar saída.
