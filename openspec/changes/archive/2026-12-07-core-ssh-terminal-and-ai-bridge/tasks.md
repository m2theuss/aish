# Tasks

## 1. Estrutura do Módulo, Perfis e Workspace Efêmero

- [x] 1.1 Criar estrutura inicial de pacotes (`cmd/aish`, `internal/config`, `internal/vault`, `internal/sshx`, `internal/terminal`, `internal/ptyx`, `internal/mcpbridge`, `internal/ui`) e alinhar dependências Go (`gioui.org`, `github.com/charmbracelet/x/vt`, `github.com/aymanbagabas/go-pty`, `github.com/modelcontextprotocol/go-sdk`, `golang.org/x/crypto`, `golang.org/x/sys`, `github.com/pkg/sftp`, `github.com/godbus/dbus/v5`); verificar com `go mod tidy` e `go build ./...`.
- [x] 1.2 Implementar perfis declarativos reais de CLIs (`claude` com `--mcp-config <workspace>/mcp.json --strict-mcp-config --disallowedTools Bash,Edit,Write,NotebookEdit` e `-c` na continuação; `gemini` com `<workspace>/.gemini/settings.json` usando `httpUrl` + `--skip-trust -i` e `-r latest` na continuação; `codex`, `opencode` e customizáveis) e gerenciador de workspace efêmero por aba (`CLAUDE.md`, `GEMINI.md`, `AGENTS.md`, contexto do servidor, `$PWD`, modo RO/RW, ~60 linhas visíveis e log MCP) em `internal/config` com testes unitários.

## 2. Cofre Nativo do SO e Catálogo Direto de Servidores

- [x] 2.1 Refatorar catálogo de servidores (`servers.json`) em `internal/config` para abertura direta sem senha/PIN mestre (removendo Argon2id/AES-GCM), preservando escrita atômica `0600`, CRUD, filtro e validação estrita de `credential_ref` (`aish:cred:<uuidv4>`); validar com testes unitários.
- [x] 2.2 Implementar interface de cofre nativo em `internal/vault` com backend Win32 Credential Manager (`vault_windows.go`) e Linux D-Bus Secret Service (`vault_linux.go`) usando referências opacas por UUID; verificar via testes de integração/mock para gravação, leitura e remoção de senhas, chaves privadas e passphrases.

## 3. Multiplexação SSH/SFTP e Verificação TOFU

- [x] 3.1 Implementar `internal/sshx` com gerenciamento de conexão única `*ssh.Client`, verificação de host key TOFU persistida em `known_hosts`, autenticação por senha/chave privada/passphrase e keepalive periódico; verificar com testes contra servidor SSH em memória (`golang.org/x/crypto/ssh`) cobrindo primeira conexão TOFU e bloqueio de chave divergente.
- [x] 3.2 Implementar canais multiplexados em `internal/sshx` (canal PTY interativo, subsistema `*sftp.Client` persistente, executor `NewSession` sem PTY com timeout e truncamento *head/tail* e suporte preparado a `sudo -S` em memória para modo Escrita) além de leitura SFTP paginada por janela (`offset`/`limit`) e `Stat()`/`Seek()` pelo fim; verificar com testes unitários/integrados de truncamento, leitura parcial e `sudo -S`.

## 4. Emulador VT100/ANSI e Roteamento do Gatilho `@`

- [x] 4.1 Implementar engine de terminal em `internal/terminal` acoplando `github.com/charmbracelet/x/vt` (`SafeEmulator`), histórico de scrollback (5.000 linhas), seleção de texto e clipboard, extração das últimas ~60 linhas visíveis, detecção de *alternate screen* e rastreamento resiliente de `$PWD` (`OSC 7` + detecção local de comandos `cd`); verificar com testes unitários cobrindo ANSI/TrueColor, scrollback, seleção, resize, `OSC 7`/`cd` e extração de contexto.
- [x] 4.2 Implementar máquina de estados de entrada para o gatilho `@` em `internal/terminal` (interceptação no início de linha em buffer normal, edição local com Backspace/setas/paste, cancelamento `Esc`/`Ctrl+C`, escape `@@`, bloqueio em *alternate screen* e parsing `@<agente> <prompt>` vs `@ <prompt>`); verificar com testes unitários para todos os casos de borda.

## 5. Pseudoterminal Local Nativo (`ptyx`)

- [x] 5.1 Implementar abstração `LocalPTY` em `internal/ptyx` usando `github.com/aymanbagabas/go-pty` (ConPTY no Windows 10/11 e `/dev/ptmx` no Linux), suportando spawn de CLI local no workspace efêmero da aba (`cmd.Dir`), leitura/escrita assíncrona, `Resize(cols, rows)` e encerramento limpo; verificar com testes automatizados executando processo CLI de teste com saída ANSI e redimensionamento no SO alvo.

## 6. Ponte MCP Efêmera e Gate Somente Leitura

- [x] 6.1 Implementar servidor MCP efêmero em memória (`127.0.0.1:0` + Bearer token aleatório por invocação) e transporte `stdio` proxy (`aish --mcp-bridge <url>`) usando `github.com/modelcontextprotocol/go-sdk/mcp` em `internal/mcpbridge`, expondo `sftp_list`, `sftp_stat`, `sftp_read`, `sftp_tail`, `sftp_write`, `sftp_patch` e `ssh_exec` com registro resumido de ações no workspace da aba; verificar com testes HTTP/JSON-RPC de autenticação, rejeição sem token e execução das ferramentas sobre mock/SSH em memória.
- [x] 6.2 Implementar política de segurança Somente Leitura vs Escrita em `internal/mcpbridge`: allowlist léxica diagnóstica (`journalctl`, `systemctl status`, `ps`, `df`, `free`, `uptime`, `ss`, `netstat`, `docker ps`, `docker logs`, `tail`, `head`, `cat`, `ls`, `stat` sem metacaracteres de encadeamento/redirecionamento), canal de confirmação 1-clique para demais comandos `exec`, aprovação explícita de `sudo -S` apenas no modo Escrita, bloqueio de escrita SFTP em modo RO e toggle atômico em tempo real; verificar com testes unitários cobrindo bypass attempts (`|`, `;`, `>`, `&&`, `$(`), aprovação/negação 1-clique e alternância RO/RW ao vivo.

## 7. Interface Gráfica Minimalista em Gio (`ui`)

- [x] 7.1 Implementar abertura direta na janela principal escura em `internal/ui` usando `gioui.org`: barra lateral recolhível com filtro em tempo real, formulário "Adicionar Servidor" (Nome, Cor, IP/Host, Porta, Usuário, Senha/Chave Privada) e barra de abas com indicador colorido + duplo clique abrindo sessão SSH; verificar via teste manual/smoke de abertura da janela e fluxo completo de cadastro e abertura de aba.
- [x] 7.2 Implementar renderizador GPU de terminal a 60 FPS no Gio acoplado ao `internal/terminal`, integrando banner inline de composição `@`, alternância transparente do viewport para `LocalPTY` no workspace da aba durante execução da IA, prompt de confirmação 1-clique da ponte MCP (e aprovação `sudo -S`), botão rápido RO/RW por aba e retorno fluido ao prompt SSH; verificar por inspeção visual e benchmark de renderização sob stream intenso de saída.

## 8. Integração End-to-End e Orçamento de Recursos

- [x] 8.1 Executar validação ponta a ponta no Windows 10/11 e Linux: abertura direta -> duplo clique -> sessão SSH -> `@<cli>` em Modo Somente Leitura -> confirmação 1-clique -> toggle Modo Escrita -> edição via SFTP / continuação `-c` / `-r latest` -> retorno ao prompt SSH; verificar `go test ./...`, tamanho do binário compilado (`-ldflags="-s -w"`, alvo `< 25 MB`) e consumo de memória em repouso (alvo `< 80 MB`).
