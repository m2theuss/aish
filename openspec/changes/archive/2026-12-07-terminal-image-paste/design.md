# Design

## Context

Estado observado no código:

- O Gio v0.9.0 (cópia em `third_party/gioui.org`) só lê texto da área de transferência: `clipboard.ReadCmd` devolve `transfer.DataEvent` de texto. Nos três backends (`os_x11.go`, `os_wayland.go`, `os_windows.go`) a lista de tipos é só de texto (`text/plain`, `UTF8_STRING`, `CF_UNICODETEXT`). Colar uma imagem não gera evento nenhum, por isso hoje "nada acontece".
- Ctrl+Shift+V e o clique direito sem seleção executam `ReadCmd` em `terminal_view.go`; o texto chega como `terminal.KeyPaste` e `TabSession.HandleKey` o envia ao agente com `terminal.PasteBytes(text, engine.BracketedPaste())`.
- O agente roda com `Dir: Workspace.Dir()` (workspace efêmero da aba, `os.MkdirTemp`, modo 0700), removido por `TabWorkspace.Close()` ao fechar a aba.
- Os presets são `agy`, `claude`, `gemini`, `codex` e `opencode` (`config.DefaultProfileRegistry`). `agents.json` é editável pelo usuário; `CLIProfile` ainda não tem campo de capacidades.
- O build Linux usa CGO (janela Wayland/X11); o Windows compila com `CGO_ENABLED=0`.

Ver proposal.md para a motivação.

## Goals / Non-Goals

**Goals:**
- Registrar o que cada agente aceita e definir a entrega a partir disso.
- Colar PNG e JPEG como arquivo temporário e caminho no prompt, sem tocar na tela do agente quando recusar.
- Funcionar no Windows (sem CGO) e no Linux (Wayland e X11).

**Non-Goals:**
- Reescrever a leitura de área de transferência do Gio, nem suportar macOS.
- Outros formatos além de PNG e JPEG, redimensionar ou recomprimir imagens.
- Enviar a imagem por protocolo próprio de terminal (Kitty, Sixel) ou encaminhar Ctrl+V ao agente.
- Mudar o gatilho `@`, a ponte MCP, a rolagem, o seletor de sessões ou o modo leitura e edição.

## Investigação por agente (matriz)

Fontes consultadas em 2026-12-08, a maioria de terceiros; a confiança diz o que ainda precisa de confirmação prática (tarefa 1.1). Nenhuma das linhas abaixo foi verificada executando o agente; só `claude` 2.1.337 e `agy` 1.5.25 estão instalados nesta máquina, e o `--help` de ambos não lista flag de imagem.

| Agente | Imagem colada | Caminho de arquivo no prompt | Formato citado | Confiança |
|---|---|---|---|---|
| `claude` | Sim, Ctrl+V (Alt+V no Windows) lê a área de transferência do SO | Sim, caminho digitado ou arrastado no prompt | PNG e JPEG usuais; lista completa não confirmada | Média: guias e issues de terceiros, não a doc oficial |
| `codex` | Sim, atalho divergente entre fontes (Ctrl+V ou Cmd+V) | Flag `-i/--image` documentada; colar caminho na TUI não confirmado | PNG e JPEG (doc oficial); GIF e WebP citados por terceiros | Média para a flag, baixa para o caminho colado |
| `gemini` | Sim no Linux e Windows desde a v0.26 (notas de versão); falha com `image/bmp` no WSL2 | Sim: caminho válido colado recebe o prefixo `@` (PR 14832) | PNG; JPEG relatado com falha no macOS | Média |
| `opencode` | Sim, Ctrl+V (doc oficial de anexos); falhas relatadas no Linux/Wayland e WSL2 | Arrastar expõe o caminho; `@caminho` relatado falhando | Não informado | Baixa |
| `agy` | Sim, Ctrl+V anexa imagem; atalho alternativo no Windows quando o terminal intercepta | Sim, caminho absoluto no prompt (doc de prompting) | PNG e JPEG; erro de leitura corrigido na 1.1.11 | Média |

Fontes: docs do Claude Code e issues em github.com/anthropics/claude-code (22377, 32005, 12644, 22353); developers.openai.com/codex/cli/features e a referência de linha de comando; PR 1580 e 14832 do google-gemini/gemini-cli e issue 22274; docs de anexos do OpenCode e issues 10154 e 13322; antigravity.google/docs/cli/prompting e o CHANGELOG do antigravity-cli.

### Confirmação prática (2026-12-08, tarefa 1.1)

Teste com os dois binários instalados, em modo `-p` (sem TUI), com uma imagem PNG e uma JPEG de cor sólida criadas no momento e a pergunta "qual a cor dominante", dentro de um diretório de trabalho próprio, como o workspace da aba:

| Agente | Versão | PNG por caminho absoluto | JPEG por caminho absoluto | Caminho com espaços entre aspas duplas | Observação |
|---|---|---|---|---|---|
| `claude` | 2.1.337 | Sim (respondeu "Red") | Sim | Sim | `@arquivo` com espaço escapado também funcionou |
| `agy` | 1.5.25 | Sim (respondeu "Red") | Sim | Sim | |
| `codex`, `gemini`, `opencode` | | Não confirmado | Não confirmado | Não confirmado | Binários não instalados nesta máquina |

Limites do teste: o modo `-p` lê o arquivo pela ferramenta de leitura do agente, e não exercita a TUI interativa (detecção de caminho colado, Ctrl+V). Foi feito pela conta do próprio usuário, com duas imagens de 64x64. A confirmação da TUI interativa fica para o uso real e para a revisão do usuário.

Conclusão da investigação: todos os agentes lêem a área de transferência do SO por conta própria quando recebem o atalho de colar (a imagem não precisa passar pelo aish), mas isso depende da ferramenta do SO, do terminal e da versão, e os relatos de falha são frequentes (Wayland, WSL2, Windows). O caminho de arquivo no prompt é a única forma comum a todos e independe da área de transferência do agente; por isso é a entrega escolhida, como pediu o pedido original.

## Decisions

- **Capacidade por perfil:** campo opcional `image_paste` em `CLIProfile` (`"path"` ou `"none"`, `omitempty`). Vazio vale o padrão do preset pelo nome do perfil e `none` para perfil personalizado. Padrões definidos na tarefa 1.2: `claude` e `agy` em `path` (confirmados na prática, PNG, JPEG e caminho com espaços entre aspas); `gemini` em `path` porque a leitura de imagem por `@caminho` e a colagem de caminho com prefixo `@` são documentadas, mas sem confirmação local (binário ausente); `codex` e `opencode` em `none`, porque o caminho colado não está confirmado (o `codex` só tem a flag `-i` de lançamento; o `@caminho` do `opencode` é relatado como falho). Quem confirmar um deles muda uma linha em `agents.json`. Alternativa descartada: detectar a capacidade em tempo de execução, que não é possível de forma confiável.
- **Entrega:** gravar o arquivo e colar o caminho absoluto com `terminal.PasteBytes(path, engine.BracketedPaste())`, como o colar de texto, sem Enter. Caminho com espaço (comum no `%TEMP%` do Windows) é colocado entre aspas duplas; a tarefa 1.1 confirma por agente se o prompt aceita aspas.
- **Origem da imagem:** novo pacote `internal/clipimage` com a interface `Reader { Image(ctx) (Image, error) }` e `Image{Data []byte, Format}`. Erros tipados: `ErrNoImage`, `ErrUnsupportedFormat`, `ErrTooLarge`, `ErrNoTool`. Em testes entra um leitor falso.
- **Linux:** `exec` de `wl-paste --list-types` e `wl-paste --type image/png` (Wayland, escolhido por `WAYLAND_DISPLAY` ou `XDG_SESSION_TYPE`) ou `xclip -selection clipboard -t TARGETS -o` e `-t image/png -o` (X11), tentando a outra ferramenta se a da sessão faltar. Preferência `image/png`, depois `image/jpeg`. Alternativa descartada: estender os backends Wayland e X11 do Gio (transferência por `wl_data_offer` e INCR no X11) por custo e risco muito maiores; ferramentas ausentes recebem mensagem, não erro silencioso.
- **Windows:** `golang.org/x/sys/windows` com `OpenClipboard`, `IsClipboardFormatAvailable`, `RegisterClipboardFormat("PNG")` e `CF_DIB`/`CF_DIBV5`; DIB vira PNG com `golang.org/x/image/bmp` ou um cabeçalho BMP montado a mão, tudo sem CGO. A leitura tenta abrir a área de transferência algumas vezes (ela costuma estar em uso) e libera sempre.
- **Fluxo e threads:** o pedido de leitura de texto do Gio (`ReadCmd`) continua sendo feito na hora, como hoje, e em paralelo uma goroutine consulta a imagem. Os dois nunca colam juntos: área de transferência só com imagem não gera evento de texto, e com texto (mesmo com imagem) o leitor responde `ErrHasText` e a goroutine não faz nada. Assim o colar de texto e os testes existentes não mudam e nada espera pela leitura de imagem. Com a barra de composição do `@` aberta a consulta é pulada. Sem ferramenta no Linux (`ErrNoTool`), o aviso só aparece se nenhum texto chegar em 400 ms. A leitura nunca roda na thread de desenho e tem tempo limite de 3 s. O mesmo vale para Ctrl+V.
- **Detecção do formato:** pelos bytes (assinaturas PNG e JPEG), não pelo tipo informado; o limite de 5 MiB vale sobre os bytes lidos, e a leitura é limitada a 5 MiB mais um para não carregar uma imagem enorme na memória. O valor de 5 MiB segue o limite por imagem da API de visão dos agentes baseados em Claude; é uma suposição registrada.
- **Arquivos:** `images/aish-paste-<AAAAMMDD-HHMMSS>-<n>.{png|jpg}` dentro do workspace da aba, criados com `O_EXCL` e modo 0600, diretório 0700. Gravação falha remove o arquivo. O workspace já é removido por completo ao fechar a aba (`TabWorkspace.Close`); não há remoção por sessão de agente para o agente poder reler o arquivo depois.
- **Avisos:** estado `notice` por aba (texto e prazo de 5 s), desenhado no canto inferior direito do terminal, fora da tela do agente, com os textos novos em `agent.imagepaste.*` no i18n em inglês e português, sem travessões.
- **Sem agente:** a colagem de imagem sem agente em primeiro plano só mostra o aviso e não toca o shell SSH nem a barra de composição do `@`.
- **Testes:** leitor falso para o fluxo completo (arquivo criado, caminho recebido pelo agente de teste por `dd`, aviso para `none`, limites, formatos, texto vencendo imagem); ferramentas falsas (`wl-paste` e `xclip` em scripts no `PATH`) para o leitor Linux; conversão de DIB como função pura; build Windows na verificação; limpeza checada ao fechar a aba e na falha de gravação.

## Risks / Trade-offs

- A matriz vem em boa parte de fontes de terceiros; só `claude` e `agy` foram confirmados, e em modo `-p`. `gemini` em `path` é a aposta menos garantida. Mitigação: `image_paste` é editável em `agents.json` e os não confirmados com dúvida maior (`codex`, `opencode`) ficam `none`.
- Linux depende de `wl-paste` ou `xclip` instalados; sem eles a imagem não cola (mensagem explica). É um dependência opcional de execução local, não afeta o servidor remoto (Zero-Footprint Remoto continua valendo).
- Imagens ficam em disco até fechar a aba; um travamento do aish deixa o diretório temporário (já é o caso do workspace hoje). Fora de escopo.
- `%TEMP%` com espaços no Windows pode confundir agentes; mitigado por aspas e por teste.
- 5 MiB pode ser pequeno para telas 4K sem compressão (PNG), mas evita erro de API do agente; o limite é uma constante fácil de mudar.

## Open Questions

- O caminho colado de `codex`, `gemini` e `opencode` funciona na TUI? Sem os binários aqui, `codex` e `opencode` ficam `none` e `gemini` fica `path`; a confirmação depende de quem os usa.
- O limite de 5 MiB deve ser configurável? Suposição: não, para manter o escopo mínimo.
