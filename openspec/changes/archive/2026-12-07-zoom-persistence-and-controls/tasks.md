# Tasks

## 1. Configurações

- [x] 1.1 Criar em `internal/settings` a leitura e a gravação atômica do `settings.json` que preservam campos desconhecidos (modo 0600, mutex), com testes de preservação, permissão e arquivo corrompido
- [x] 1.2 Fazer `i18n.SavePreference` e `LoadPreference` usarem essa preservação, com testes de que idioma e zoom não se apagam
- [x] 1.3 Implementar carregar e validar o zoom (inteiro de 60 a 250, senão 100) e salvar o zoom, com testes de arquivo ausente, corrompido, sem campo e valores 500, 10, "abc", negativo e decimal

## 2. Restaurar e salvar no app

- [x] 2.1 Aplicar o zoom salvo em `NewApp` antes do primeiro desenho
- [x] 2.2 Salvar o zoom quando muda, com agrupamento de 400 ms, fora da thread de desenho, concluindo a gravação pendente ao fechar, com testes de salvar e restaurar

## 3. Barra e menu

- [x] 3.1 Trocar o texto de zoom da barra por um botão com só o percentual, em qualquer largura, e remover `zoom.hint` e `wideBarDp` se ficarem sem uso
- [x] 3.2 Implementar o menu flutuante com menos, mais (desenhados como formas) e `Voltar a 100%`, que fecha ao clicar fora, com os textos em português e inglês sem travessões
- [x] 3.3 Testes do menu (abrir, mais, menos, 100%, limites 60 e 250, fechar fora) e dos atalhos Ctrl +, Ctrl -, Ctrl 0 e Ctrl com a roda, incluindo a barra sem texto de atalhos

## 4. Documentação

- [x] 4.1 Atualizar `docs/usage.md` e `docs/pt-BR/uso.md` (barra com o percentual, menu, atalhos, zoom salvo em `settings.json` e valor padrão)

## 5. Verificação

- [x] 5.1 Rodar `go vet ./...`, `go build ./...`, build Windows e `go test -count=1 -timeout 280s ./...`, confirmando que terminal, rolagem e sessões de agente não mudaram, e registrando o resultado e as falhas conhecidas (`internal/ptyx` e o teste intermitente do seletor)

Resultado da verificação (5.1): `go vet ./...`, `go build ./...` e o build Windows (`GOOS=windows CGO_ENABLED=0`) passam. `go test ./...` passa em todos os pacotes, exceto `internal/ptyx` (`TestLocalPTYSpawnDirEnvANSIAndResize`, falha prévia, `ptyx/pty.go` intocado). O teste intermitente do seletor não falhou nesta rodada. Terminal, rolagem e sessões de agente não foram alterados. O zoom é salvo por `internal/settings` (campo `zoom` do `settings.json`, junto do idioma).
