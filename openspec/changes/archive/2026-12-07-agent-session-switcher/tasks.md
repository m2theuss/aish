# Tasks

## 1. Modelo e cor da sessão

- [x] 1.1 Adicionar `Color` a `AgentInfo` e preenchê-la em `AgentsSnapshot` a partir de uma paleta fixa de 8 cores escolhida por `ID`, sem verde nem amarelo, com teste de estabilidade
- [x] 1.2 Criar o modelo puro do seletor (itens na ordem de criação, altura da lista limitada a 8 itens e à janela, detecção de truncamento) com testes para 0, 1, 2, 3 e muitas sessões

## 2. Seletor na barra da sessão

- [x] 2.1 Remover `layoutAgentsBar` e a linha dela em `layoutActiveTabWorkspace`, mantendo a ação dos botões por sessão em `app.go`
- [x] 2.2 Desenhar o botão do seletor na barra da sessão (ponto de cor, contagem), oculto sem sessões, sem mexer no botão de modo
- [x] 2.3 Desenhar a lista flutuante com item (cor, nome com reticências, estado em verde ou amarelo), fechar ao clicar fora
- [x] 2.4 Trocar o indicador por Retomar (suspensa) ou Suspender (ativa) e Encerrar ao passar o mouse, agindo direto na sessão
- [x] 2.5 Lista com rolagem vertical e barra fina, rolando até a sessão nova, e dica com o nome completo para nomes truncados

## 3. Textos e documentação

- [x] 3.1 Adicionar os textos novos ao catálogo i18n em inglês e português, sem travessões, e ajustar `agent.suspended`
- [x] 3.2 Atualizar `docs/usage.md` e `docs/pt-BR/uso.md` (seção de agentes) para descrever o seletor no lugar da barra de agentes

## 4. Testes e verificação

- [x] 4.1 Testes de interface para uma, duas e três sessões, estado suspenso, hover com ações Retomar, Suspender e Encerrar, nome longo com dica e rolagem da lista, com render headless
- [x] 4.2 Confirmar que suspender, retomar, encerrar, o modo leitura e edição e a rolagem do terminal seguem iguais, rodar `go vet ./...`, `go build ./...`, build Linux e `go test -count=1 -timeout 120s ./...`, e registrar o resultado, incluindo a falha prévia de `internal/ptyx`
  - Resultado de 2026-12-08: `go vet`, `go build ./...`, build Linux (`CGO_ENABLED=1`) e build Windows passam; todos os pacotes de teste passam, exceto `internal/ptyx` (`TestLocalPTYSpawnDirEnvANSIAndResize`, timeout de 10 s: falha pré-existente, `ptyx/pty.go` não foi alterado). Suspender, retomar, encerrar, modo leitura e edição e rolagem do terminal seguem cobertos pelos testes existentes, que passam.

## 5. Nomes únicos e renomeação

- [x] 5.1 Separar o nome de exibição do nome do perfil em `AgentSession` e `AgentInfo`, usando o nome de exibição na lista, na dica, no título da aba e nas mensagens do shell, mantendo `Name` para MCP e continuação
- [x] 5.2 Implementar `uniqueAgentName` e aplicar ao registrar a sessão sob o lock da aba (`agy`, `agy 1`, `agy 2`, menor número livre, sem diferenciar maiúsculas)
- [x] 5.3 Implementar `RenameAgent` com validação de vazio e duplicado na conexão, aceitando o próprio nome
- [x] 5.4 Mostrar o rótulo com o nome da sessão em primeiro plano na barra da sessão
- [x] 5.5 Abrir o campo de renomear por duplo clique no nome, na lista e na barra da sessão, com Enter para confirmar, Esc e clique fora para cancelar, e mensagem de erro com o campo aberto
- [x] 5.6 Adicionar os textos novos (nome vazio, nome em uso, dica do campo) ao catálogo i18n em inglês e português, sem travessões
- [x] 5.7 Atualizar `docs/usage.md` e `docs/pt-BR/uso.md` com a numeração padrão e a renomeação
- [x] 5.8 Testes: numeração padrão (um, dois, três e número liberado), duplo clique na lista e na barra, renomeação com Enter, cancelamento com Esc sem fechar a sessão, vazio e duplicado (com e sem diferença de maiúsculas), nome do perfil intacto
- [x] 5.9 Rodar `go vet ./...`, `go build ./...`, build Linux e `go test -count=1 -timeout 120s ./...` e registrar o resultado, incluindo a falha prévia de `internal/ptyx`
  - Resultado de 2026-12-08 (grupo 5): `go vet`, `go build ./...`, build Linux (`CGO_ENABLED=1`) e build Windows passam; todos os pacotes de teste passam, exceto `internal/ptyx` (`TestLocalPTYSpawnDirEnvANSIAndResize`, timeout de 10 s: falha pré-existente, `ptyx/pty.go` não foi alterado).
