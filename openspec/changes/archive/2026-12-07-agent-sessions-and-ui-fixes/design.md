## Context

Hoje `TabSession` mantém um único agente (`agentPTY`, `agentBridge`, `agentCancel`) e todo o texto do agente é escrito no mesmo `Engine` do shell SSH. `launchAgent` só encerra o modo de agente quando `ptySess.Read` retorna erro; no ambiente de desenvolvimento, `Read` do PTY não retorna EOF após o filho sair (o teste `TestLocalPTYSpawnDirEnvANSIAndResize` mostra a saída completa e depois bloqueia). `StopAgent` cancela o contexto e fecha o PTY, mas não garante que o laço de leitura termine. `ParseAtCommand` exige prompt. `ptyx.Spawn` resolve o comando com `exec.LookPath` usando o PATH do processo. As fontes são só as do `gofont`, com `NoSystemFonts`. A barra da aba usa `Inset` com altura derivada do texto. Ver proposal.md.

## Goals / Non-Goals

**Goals:**
- Várias sessões de agente por aba, com suspender/retomar/encerrar, sem tocar na conexão SSH.
- Retorno confiável do gatilho `@` após parar/suspender/terminar.
- Resolução de executável estável independente do launcher.
- Fallback de glifos e logo iguais nas duas plataformas.

**Non-Goals:**
- Mudar RO/RW, allowlist, TOFU ou a ponte MCP (cada sessão continua usando sua ponte exatamente como hoje).
- Persistir sessões de agente entre execuções do aish.
- Emulação de multiplexação (tmux) no servidor remoto: tudo é local.

## Decisions

1. **`AgentSession` por agente**: struct com `id`, nome, `*ptyx.Session`, bridge, cancel, cleanup, estado (`Active`/`Suspended`) e **seu próprio `terminal.Engine`** para a tela do agente. `TabSession` passa a ter `agents []*AgentSession` e `foreground` (nil = shell). A `TerminalView` desenha o engine do primeiro plano (shell ou agente). Alternativa rejeitada: continuar escrevendo tudo no engine do shell, pois não permite restaurar a tela de um agente suspenso nem manter vários.
2. **Suspender**: tira o agente do primeiro plano (a saída continua sendo lida e escrita no engine do agente, para preservar contexto) e, em Unix, envia `SIGSTOP` ao grupo do processo para pausar a atividade; "Retomar" envia `SIGCONT`. No Windows não há equivalente confiável no ConPTY; lá "Suspender" apenas desanexa (o agente segue em segundo plano) e isso é documentado. Alternativa: sempre só desanexar; rejeitada porque o pedido é pausar a ação atual.
3. **Roteador**: `InputRouter` ganha `OnAgentDetached()` (mesmo efeito de `OnAgentExited` para o modo, sem tratar como fim) e `OnAgentAttached()`. `HandleKey` em modo agente continua enviando bytes ao PTY do primeiro plano.
4. **Garantia de saída do modo agente**: `StopAgent`/`Encerrar` mata o processo e fecha o PTY, e o laço de leitura roda em goroutine; um *watcher* aguarda `ptySess.Done()` e, se a leitura não terminar em ~1 s depois do processo sair, descarta o PTY e finaliza a sessão. Assim o modo volta ao shell mesmo quando `Read` não devolve EOF. Antes de implementar, reproduzir o defeito em teste (`ui`/`terminal`) para confirmar a causa; não alterar `ptyx/pty.go` salvo que a causa esteja nele, pois esse pacote não faz parte do pedido.
5. **`@` sem prompt**: `ParseAtCommand` aceita `@nome` (prompt vazio). `Resolve` descarta `{{prompt}}` vazio e, quando o argumento imediatamente anterior é um flag de prompt (`-i`, `--prompt`, `resume`/`--last` não são afetados), descarta o par. `@` e `@ ` sem nome continuam inválidos. A lista de agentes (nomes de `ProfileRegistry`) é exibida na barra de composição quando o texto é `@` ou prefixo de nome, com atalho Tab para completar.
6. **Resolução de PATH** em novo `internal/shellenv`: `Path()` executa uma única vez, em goroutine com timeout de 3 s, `$SHELL -ilc 'printf %s "$PATH"'` (apenas Unix), cacheia, e junta ao PATH do processo e a diretórios comuns. `LookPath(name)` procura nesse PATH ampliado e devolve caminho absoluto; `launchAgent` usa esse caminho (que `ptyx.Spawn` aceita) e injeta o `PATH` ampliado em `Env`. Erro `NotFoundError{Name}` vira mensagem i18n com sugestão. No Windows basta o PATH do processo mais `%LOCALAPPDATA%` comuns. O shell é executado só com argumentos fixos, sem interpolar dados do usuário.
7. **Glifos**: embutir uma fonte monoespaçada de símbolos com cobertura de Box Drawing, Block Elements e setas (candidata: DejaVu Sans Mono, licença permissiva; confirmar licença e peso antes de adicionar ao repositório) como último elemento da coleção do `text.Shaper`, de forma que só glifos ausentes nas fontes Go usem o fallback. No terminal, o desenho continua por célula (largura fixa). Alternativa: carregar fontes do sistema (`seguisym.ttf`, `DejaVuSansMono.ttf`); mantida apenas como complemento opcional, pois a disponibilidade varia entre máquinas.
8. **Logo e janela**: desenhar a logo (já embutida) na barra superior à esquerda; `app.ID("aish")` em `window_gio.go` (`app.AppID`/opção disponível na versão do Gio em uso, a confirmar); `packaging/aish.desktop` com `StartupWMClass=aish` e `--install-desktop` opcional em `cmd/aish` que copia `.desktop` e ícone para `~/.local/share`.
9. **Título da aba**: calcular a altura de linha do texto, definir altura fixa da aba (36 dp) e usar `layout.Center`/`Flex{Alignment: Middle}` com o quadrado de cor centrado no mesmo eixo; o indicador da aba ativa fica fora do conteúdo (desenhado nos 2 px inferiores) e o conteúdo é centrado na área restante. Teste com métricas calculadas, não visual.
10. **Painel de sessões**: faixa abaixo da barra da aba (microbarra) com "chips" por agente (nome, estado, Retomar/Encerrar) e botão "Suspender" no agente em primeiro plano; oculta quando não há agentes. Textos em en/pt-BR.

11. **Ctrl+C no agente**: o `^C^C` visível indica que o modo agente continua ativo depois que o processo morreu (mesmo defeito da decisão 4). O roteador passa a contar Ctrl+C em modo agente: o byte `0x03` segue ao PTY; o segundo em 2 s dispara `Interrupt` ao grupo e, após 1 s sem saída do processo, `Kill`; em todos os casos o watcher da decisão 4 encerra a sessão e chama `OnAgentExited`. Ctrl+C em modo shell e na composição não muda.
12. **Dica do `@` e textos fixos**: mover todas as strings da barra de composição (`Enter: executar...`, `Ex: @ verifica...`) e as mensagens escritas no terminal pelo aish (cabeçalho e rodapé do agente, "conecte ao servidor...", erros de ponte) para `internal/i18n`, com chaves `compose.hint.*`, `agent.header`, `agent.footer`. Exemplos genéricos: `@<agente> <o que você quer fazer>` e `@<nome do agente> <faça X>` (en: `@<agent> <what you want to do>`). Sem parâmetros ou lógica novos no gatilho.
13. **Sem travessões**: os catálogos en e pt-BR não usam `-`, `–` nem `—`; nomes técnicos viram palavras ("SSH agent"/"agente SSH", "Modo leitura"), e dicas de teclas usam palavras ("Ctrl mais", "Ctrl menos" / "Ctrl plus", "Ctrl minus"). O rótulo `READ-ONLY` do cabeçalho do agente passa a usar o nome de modo localizado. Um teste percorre todos os valores dos catálogos e falha se encontrar esses caracteres. Fora do escopo: dados do usuário (nomes e hosts), saída remota, flags de linha de comando, documentação e specs.

## Risks / Trade-offs

- [Refatoração do `TabSession` pode regredir o fluxo atual] → Introduzir `AgentSession` mantendo um único agente funcionando primeiro e cobrir com os testes existentes e novos.
- [`SIGSTOP` no grupo de processos pode deixar filhos do agente pausados no meio de uma operação] → Documentar; "Encerrar" sempre mata o grupo (`SIGCONT` seguido de `SIGKILL`).
- [Executar o shell de login pode ser lento ou imprimir lixo] → Timeout, cache, extração só do valor entre marcadores, ignorar em caso de erro.
- [Fonte embutida aumenta o binário] → Medir; orçamento de 25 MB (hoje ~18,5 MB).
- [Teste E2E atual de `ui` e testes de `ptyx` já falham/travam] → O teste novo de parada não deve depender de EOF do PTY; registrar a causa encontrada.
- [Ctrl+C duplo pode encerrar um agente que ainda trabalha] → Exige dois acionamentos em 2 s; documentar o atalho.
- [Remover hífens de rótulos pode reduzir clareza de siglas e atalhos] → Reescrever com palavras e cobrir com teste de catálogo.
- [Mudança de `ParseAtCommand` altera testes existentes] → Atualizar os testes que esperam rejeição de `@agente`.

## Migration Plan

Sem mudança de dados persistidos. O comportamento de um único agente permanece compatível; as novas ações só aparecem com agentes ativos.

## Open Questions

- Fonte exata de símbolos (DejaVu Sans Mono vs. Noto Sans Symbols 2) e licença: decidir na implementação, sem alterar specs.
- "05 ·" no título: confirmar na implementação de onde vem o número (contador da aba) para incluí-lo no alinhamento.
