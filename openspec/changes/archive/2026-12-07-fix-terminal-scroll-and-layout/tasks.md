# Tasks

## 1. Rolagem do histórico

- [x] 1.1 Escrever teste de reprodução com o roteador de entrada do Gio injetando `pointer.Scroll` sobre o `TerminalView` (shell e agente) e identificar por que a roda não rola com resposta longa; verificar que o teste falha antes da correção. Resultado: a entrega da roda funciona em shell, app completo e agente (testes passam sem mudança); a falha reproduzida foi a visão correr junto com a saída nova (`TestReadingPositionStaysPutWhenNewOutputArrives`, "line 137" virou "line 197"), corrigida em 1.3.
- [x] 1.2 Corrigir a entrega e o tratamento da roda (faixa do filtro, passo proporcional ao delta do evento, ordem das áreas de ponteiro) no Windows e no Linux; verificar com o teste de 1.1 passando.
- [x] 1.3 Ancorar a visão na leitura: somar ao `scrollOffset` as linhas novas que entram no scrollback enquanto `scrollOffset > 0`, com limite no histórico cheio; verificar com testes de saída chegando durante a leitura e de histórico no limite em `internal/terminal`.
- [x] 1.4 Garantir tela alternativa sem rolagem do histórico e Ctrl+roda só com zoom; verificar com testes (alt screen e zoom sem mover o histórico).
- [x] 1.5 Garantir retorno ao fim ao digitar, enviar ou rolar até o fim sem perder o histórico; verificar com teste de digitação após rolagem.

## 2. Colar no shell e nos agentes

- [x] 2.1 Investigar e expor o modo de colagem entre colchetes (2004) da tela em foco na `Engine` (`BracketedPaste()`), por consulta ao emulador ou rastreando `CSI ? 2004 h/l`; verificar com teste que liga e desliga o modo.
- [x] 2.2 Enviar `KeyPaste` ao SSH e ao agente entre `ESC[200~` e `ESC[201~` quando o modo estiver ativo, removendo `ESC` e controles perigosos do texto e preservando tabulação e quebras de linha; verificar com testes de várias linhas, de texto com `ESC` e de modo desligado.
- [x] 2.3 Garantir clique direito sem seleção e Ctrl+Shift+V colando no agente em foco (com seleção, o clique direito continua copiando); verificar com teste de roteamento usando agente de teste que lê a entrada.
- [x] 2.4 Confirmar que colar na composição `@` e as regras de modo leitura e edição não mudam; verificar com os testes existentes de `internal/terminal` e `internal/ui` passando.

## 3. Layout responsivo

- [x] 3.1 Definir tamanho mínimo da janela, largura mínima da barra lateral e colunas mínimas do terminal como constantes; verificar com teste que lê os valores e com a janela abrindo no mínimo.
- [x] 3.2 Recolher a barra lateral automaticamente quando o terminal ficaria abaixo do mínimo, respeitando a escolha manual; verificar com testes de layout em larguras pequenas e grandes.
- [x] 3.3 Implementar rolagem horizontal do terminal quando faltar espaço, com desenho, seleção e cursor corrigidos pelo deslocamento; verificar com teste de render em janela estreita e de seleção deslocada.
- [x] 3.4 Cobrir a barra de abas, a barra de agentes e a barra de modo em larguras pequenas sem sobreposição; verificar com teste de render headless em tamanhos pequenos e grandes e em zooms diferentes.

## 4. Documentação e verificação

- [x] 4.1 Documentar rolagem, colar e comportamento em janelas pequenas em `docs/usage.md` e `docs/pt-BR/uso.md`, e atualizar os READMEs se citarem atalhos; verificar por revisão de links e comandos.
- [x] 4.2 Rodar `go vet ./...`, `go build ./...`, build Linux com `CGO_ENABLED=1` e `go test -count=1 -timeout 120s ./...`; registrar resultado e a falha pré-existente de `internal/ptyx`, sem marcar como concluído o que não passou.
  - Resultado de 2026-12-07: `go vet`, `go build ./...`, build Linux (`CGO_ENABLED=1`, 20,2 MB) e build Windows passam; todos os pacotes de teste passam, exceto `internal/ptyx` (`TestLocalPTYSpawnDirEnvANSIAndResize`, timeout de 10 s: falha pré-existente, `ptyx/pty.go` não foi alterado).
  - Correção de 2026-12-07 (rolagem do agente, a pedido): a visão agora acompanha o histórico mesmo cheio (limite de 2000 linhas), usando um contador de linhas empurradas no vt local (`third_party/vt/PATCHES.md`); agente em tela alternativa recebe a roda como relatório de mouse (SGR ou legado) ou setas, sem tocar no histórico do shell. Change não arquivada, aguardando confirmação.
