# Tasks

## 1. Medição

- [x] 1.1 Medir a altura e o centro vertical dos botões `Agentes: N`, `Modo leitura` e `Modo edição` com o contexto de layout do teste, em zoom normal e ampliado, e registrar os valores e a causa no `design.md`

## 2. Ajuste

- [x] 2.1 (não necessária: a medição da tarefa 1.1 mostrou alturas iguais, também numa captura de tela do usuário, então nenhum ajuste de código) Ajustar `layoutSwitcherButton` para ter a altura e o alinhamento vertical do botão de modo, mudando só altura e alinhamento (cor, texto, largura, ponto e clique iguais)

## 3. Testes

- [x] 3.1 Teste de layout que renderiza a barra com os três botões (modo leitura e edição, uma e três sessões, zoom normal e ampliado) e confirma a mesma altura e o mesmo centro vertical
- [x] 3.2 (não necessária: sem mudança de comportamento nem de código nos botões, a medição mostrou alturas iguais; os testes do seletor e do renomear seguem rodando na verificação 4.1) Confirmar que o clique no seletor e no botão de modo continua com o mesmo comportamento e que os testes do seletor e do renomear seguem verdes

## 4. Verificação

- [x] 4.1 Rodar `go vet ./...`, `go build ./...`, build Windows (`GOOS=windows CGO_ENABLED=0`) e `go test -count=1 -timeout 280s ./...`, registrando o resultado e a falha prévia de `internal/ptyx`, sem alterar o terminal, a rolagem, as sessões de agente nem a colagem de imagem

Resultado da verificação (4.1): `go vet ./...`, `go build ./...` e o build Windows passam. `go test ./...` passa, exceto `internal/ptyx` (`TestLocalPTYSpawnDirEnvANSIAndResize`, falha prévia, `ptyx/pty.go` intocado) e `TestSwitcherEndFromHoverRemovesTheSession`, intermitente (falhou 2 de 20 execuções isoladas; teste de corrida de tempo do seletor, sem relação com esta change, que só extraiu `layoutModeButton`). Terminal, rolagem, sessões de agente e colagem de imagem não foram tocados.
