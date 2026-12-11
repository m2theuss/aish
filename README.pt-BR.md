<p align="center">
  <img src="assets/aish-logo.png" alt="Logo do aish" width="140">
</p>

<h1 align="center">aish</h1>

<p align="center">
  Um cliente SSH para desktop que permite chamar, de dentro de um terminal remoto, os agentes de IA de linha de comando instalados no seu computador, sem instalar nada no servidor.
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="docs/pt-BR/instalacao.md">Instalação</a> ·
  <a href="docs/pt-BR/uso.md">Uso</a> ·
  <a href="docs/pt-BR/seguranca.md">Segurança</a> ·
  <a href="docs/pt-BR/build.md">Build</a>
</p>

---

## Sumário

- [O que é o aish](#o-que-é-o-aish)
- [Como funciona](#como-funciona)
- [Recursos](#recursos)
- [Primeiros passos](#primeiros-passos)
- [Exemplos](#exemplos)
- [Requisitos](#requisitos)
- [Compilar a partir do código-fonte](#compilar-a-partir-do-código-fonte)
- [Configuração](#configuração)
- [Arquitetura](#arquitetura)
- [Modelo de segurança](#modelo-de-segurança)
- [Status e licença](#status-e-licença)

## O que é o aish

O `aish` (AI + SSH) é um cliente SSH nativo para Windows e Linux, escrito em Go. Ele abre sessões SSH comuns com uma interface renderizada por GPU (feita com [Gio](https://gioui.org), sem navegador nem WebView) e acrescenta um recurso: uma linha que começa com `@` é enviada a um agente de IA de linha de comando que roda no **seu** computador, e não ao servidor.

O agente pode inspecionar o host remoto e, se você permitir, alterá-lo. Isso acontece por uma ponte [MCP](https://modelcontextprotocol.io) local que o `aish` executa para cada aba, então o agente trabalha apenas com SSH e SFTP padrão.

**O problema que ele resolve.** Agentes de IA como Claude Code, Gemini CLI ou Codex normalmente rodam ao lado do código que editam. Para usar um deles em um servidor, você teria que instalá-lo lá, copiar chaves de API para o servidor ou colar logs de um lado para o outro. Com o `aish`, o agente, as credenciais dele e o acesso ao modelo ficam no seu computador. O servidor só enxerga um cliente SSH comum, e toda ação do agente nele passa por uma trava de segurança que você controla.

## Como funciona

1. Você conecta a um servidor e usa o shell normalmente.
2. Você digita `@claude por que o nginx está retornando 502?` no início de uma linha.
3. O `aish` captura essa linha localmente e inicia o comando `claude` em um pseudoterminal local, na mesma aba. O agente roda em uma pasta de trabalho temporária, com o sandbox aplicado.
4. O agente acessa o servidor pela ponte MCP (`127.0.0.1`, porta aleatória, token Bearer aleatório). A ponte oferece ferramentas de SFTP e de execução por SSH sobre a conexão SSH que a aba já tem.
5. Leituras rodam direto. Escritas ficam bloqueadas no **Modo leitura**, e comandos fora de uma pequena lista de diagnóstico esperam a sua aprovação com um clique.
6. Quando o agente termina, a aba volta ao prompt SSH.

```text
 Seu computador                                                  Servidor remoto
+----------------------------------------------------------+   +--------------+
| aish                                                     |   |              |
|   terminal  <-- canal de shell SSH ------------------------->  sshd         |
|        |                                                 |   |              |
|        | "@agente ..."                                   |   |  nada        |
|        v                                                 |   |  instalado   |
|   PTY local --> agente de IA (com sandbox)               |   |              |
|                      | MCP em 127.0.0.1 + token Bearer   |   |              |
|                      v                                   |   |              |
|   Ponte MCP --> SafetyGate --> canais SFTP / exec ----------->  sshd        |
+----------------------------------------------------------+   +--------------+
```

## Recursos

**Cliente SSH**

- Área de trabalho escura com abas coloridas por servidor, barra lateral recolhível com busca e barra de título escura do Win32 no Windows.
- Autenticação por senha ou "Chaves do sistema" (ssh-agent mais `id_ed25519`, `id_ecdsa` e `id_rsa` de `~/.ssh`), com arquivo de chave privada opcional por servidor.
- As host keys são verificadas com confiança na primeira conexão (TOFU) em um arquivo `known_hosts` local. Uma chave alterada exige confirmação explícita.
- Uma conexão autenticada por aba carrega o shell, o SFTP e os canais `exec`. Nada é instalado no servidor.
- Histórico de rolagem, copiar e colar, colar imagem e zoom (de 60% a 250%, salvo entre execuções).
- Interface em inglês e português (Brasil), escolhida na barra superior.

**Agentes de IA**

- `@<agente> <pedido>` executa um agente CLI local. `@<agente>` sozinho o abre de forma interativa. `@ <pedido>` usa o agente padrão do servidor. `@@` digita um `@` literal.
- Sessões de agente: `Suspender` devolve a aba ao shell mantendo o agente e a conexão SSH, e o seletor `Agentes: N` retoma, renomeia ou encerra cada sessão.
- O `agents.json` declara os agentes. Ele é criado na primeira execução com `claude`, `gemini`, `codex`, `opencode` e `agy`. Qualquer outro executável no seu `PATH` também funciona por um perfil `fallback` configurável.
- Neutro quanto ao provedor: o `aish` não chama nenhuma API de modelo. Ele apenas inicia o CLI que você escolheu.

**Segurança**

- Modo leitura por padrão, com troca por aba para o Modo edição sem reconectar.
- Banners de aprovação para comandos fora da allowlist e para `sudo`.
- A saída remota é marcada como dado não confiável antes de chegar ao agente (Prompt Shield).
- Sandbox local para o processo do agente (bubblewrap no Linux, Job Object no Windows).
- Senhas e chaves SSH ficam no cofre de credenciais do sistema, não em arquivos.

Veja o [Modelo de segurança](#modelo-de-segurança) para detalhes e limites.

## Primeiros passos

1. **Obtenha o binário.** Compile a partir do código (veja [Compilar a partir do código-fonte](#compilar-a-partir-do-código-fonte)). Os binários prontos são publicados na página Releases do repositório.
2. **Execute.** No Windows, abra o `aish.exe`. No Linux, execute `dist/aish-linux-<arquitetura>` e rode `aish --install-desktop` uma vez para criar o atalho e o ícone ([detalhes](docs/pt-BR/instalacao.md)).
3. **Adicione um servidor.** Clique em `+ Adicionar Servidor` e preencha nome, host, porta, usuário e autenticação.
4. **Conecte.** Dê duplo clique no servidor e confirme a impressão digital da host key na primeira conexão.
5. **Chame um agente.** Confirme que o comando do agente (por exemplo `claude`) está instalado e no seu `PATH` e digite `@claude <seu pedido>` no início de uma linha.

## Exemplos

```text
@claude por que o nginx está retornando 502 neste servidor?
```
Executa o Claude Code com esse pedido. Ele pode ler logs e rodar direto os comandos de diagnóstico da allowlist. Os demais comandos esperam a sua aprovação.

```text
@gemini
```
Abre o Gemini CLI como sessão interativa na aba.

```text
@ resuma as últimas 100 linhas de /var/log/syslog
```
Usa o agente padrão definido para este servidor.

```text
@@ é enviado como uma linha normal que começa com @ literal
```

Opções de linha de comando úteis (veja `aish --help`):

| Opção | Função |
| :--- | :--- |
| `--version` | Mostra a versão e sai. |
| `--config-dir <caminho>` | Usa outro diretório de configuração. |
| `--install-desktop` | Só no Linux: instala o atalho e o ícone para o usuário atual. |
| `--mcp-bridge <url>` | Roda como proxy stdio para a ponte em loopback (token em `AISH_MCP_TOKEN`). Usado por agentes que só falam MCP por stdio. |
| `--smoke-exit <duração>` | Abre a janela e sai depois do tempo informado. Usado em verificações. |

Mais sobre atalhos, sessões, rolagem e colar imagem em [docs/pt-BR/uso.md](docs/pt-BR/uso.md).

## Requisitos

**Para executar**

- Windows 10/11 ou Linux com X11 ou Wayland.
- Linux: um provedor do Secret Service (GNOME Keyring ou KWallet) para guardar senhas.
- Opcional: [bubblewrap](https://github.com/containers/bubblewrap) (`bwrap`) no Linux para o sandbox do agente. Sem ele, o agente roda sem isolamento e a aba mostra um aviso.
- Pelo menos um agente de IA CLI no seu `PATH` para usar o `@`.
- Colar imagem no Linux: `wl-clipboard` (Wayland) ou `xclip` (X11).

**Para compilar**

- Go `1.25.1` ou mais recente.
- Windows: sem toolchain C. O build do Windows usa `CGO_ENABLED=0`.
- Linux: `CGO_ENABLED=1`, um compilador C, `pkg-config` e os headers de desenvolvimento do Gio.

## Compilar a partir do código-fonte

Execute os scripts a partir da raiz do repositório.

**Windows** (PowerShell ou CMD, sem ferramentas externas):

```powershell
.\build.bat              # go vet, go test, embute o ícone, gera dist\aish-windows-amd64.exe e aish.exe
.\build.bat -SkipTests   # o mesmo, sem go test
```

**Linux** (X11/Wayland):

```bash
sudo apt install build-essential pkg-config libwayland-dev libx11-dev libxkbcommon-dev \
  libxkbcommon-x11-dev libx11-xcb-dev libxcursor-dev libxfixes-dev libegl-dev \
  libgles2-mesa-dev libvulkan-dev        # Debian/Ubuntu

./build.sh               # go vet, go test, gera dist/aish-linux-$(uname -m)
./build.sh --skip-tests  # o mesmo, sem go test
```

O `build.sh` mostra os comandos de instalação para Fedora e Arch quando falta alguma biblioteca. Comandos manuais, compilação cruzada e detalhes do ícone estão em [docs/pt-BR/build.md](docs/pt-BR/build.md).

Os testes rodam com `go vet ./...` e `go test -count=1 ./...`.

## Configuração

O `aish` guarda seus arquivos no diretório de configuração do usuário, em `aish/` (por exemplo `%AppData%\aish` no Windows e `~/.config/aish` no Linux). Use `--config-dir` para mudar o local.

| Arquivo | Conteúdo |
| :--- | :--- |
| `servers.json` | Metadados dos servidores e referências opacas de credenciais. Sem segredos. |
| `known_hosts` | Host keys aceitas com TOFU. |
| `agents.json` | Perfis de agente: `command`, `args`, `continue_args`, `empty_prompt_args`, `env`, `mcp_mode`, `image_paste`, `sandbox`, `extra_paths` e um perfil `fallback`. Editável. Um perfil cujos `args` usam um flag de prompt (`-i`, `--prompt`) deve declarar `empty_prompt_args`; sem isso, `@<agente>` sem texto deixa o flag solto. Perfis embutidos de um arquivo antigo que não tenham o campo herdam o padrão enquanto `args` e `continue_args` não forem alterados. |
| `settings.json` | Só preferências: idioma e zoom. |

## Arquitetura

```text
cmd/aish            ponto de entrada, opções de linha de comando, instalador do atalho no Linux
cmd/aish-winres     gerador do recurso de ícone do Windows usado pelo script de build
internal/ui         interface Gio: abas, barra lateral, diálogos, terminal, sessões de agente
internal/terminal   emulação VT (charmbracelet/x/vt), rolagem, seleção, gatilho "@"
internal/sshx       SSH e SFTP em uma conexão, known_hosts TOFU, exec, sudo -S
internal/ptyx       pseudoterminal local (ConPTY no Windows, /dev/ptmx no Linux)
internal/mcpbridge  servidor MCP em loopback, proxy stdio, SafetyGate, Prompt Shield
internal/sandbox    isolamento do agente (bubblewrap no Linux, Job Object no Windows)
internal/config     servers.json, agents.json, workspace temporário por aba
internal/vault      cofre de credenciais do SO (Win32 Credential Manager, Secret Service)
internal/settings   leitura e escrita do settings.json
internal/i18n       textos da interface em inglês e português
internal/shellenv   localiza executáveis de agentes pelo PATH do shell de login
internal/clipimage  lê imagens PNG e JPEG da área de transferência
internal/winres     gera o recurso de ícone .syso do Windows
packaging/          arquivo .desktop, ícone .ico, script de build cruzado
scripts/            scripts de build do Windows e do Linux (chamados por build.bat e build.sh)
third_party/        cópias locais de Gio, go-pty e x/vt, usadas por `replace` no go.mod (patches do Gio: PATCHES.md)
docs/               guias de instalação, uso, segurança e build (inglês e pt-BR)
```

Cada aba (`TabSession` em `internal/ui`) reúne a conexão SSH, o terminal, o processo de agente local opcional, o workspace temporário e a ponte MCP. Fechar a aba encerra os processos de agente, a ponte e a conexão SSH, e apaga o workspace.

A ponte MCP oferece estas ferramentas: `sftp_list`, `sftp_stat`, `sftp_read`, `sftp_tail`, `sftp_write`, `sftp_patch` e `ssh_exec`. As leituras são limitadas por linhas e bytes, e o tail busca a partir do fim do arquivo, então logs grandes nunca são baixados por inteiro.

O workspace temporário contém `CLAUDE.md`, `GEMINI.md` e `AGENTS.md`, atualizados com o servidor, o diretório remoto atual, o modo, as últimas linhas do terminal e as ações MCP recentes. Agentes que leem um desses arquivos recebem o contexto da sessão.

## Modelo de segurança

- **Nada no servidor.** Só SSH e SFTP padrão.
- **Segredos ficam no cofre do SO.** Senhas e chaves vão para o Win32 Credential Manager ou para o Secret Service do Linux. O `servers.json` guarda apenas referências opacas `aish:cred:<uuid>`. O `aish` nunca copia arquivos de chave, e as chaves do ssh-agent são usadas só para assinar.
- **Verificação de host key.** TOFU com `known_hosts`. Uma chave alterada aparece como alerta e precisa ser substituída explicitamente.
- **Modo leitura por padrão.** No Modo leitura, escritas SFTP são bloqueadas. O `ssh_exec` roda sem confirmação apenas para `journalctl`, `systemctl status`, `ps`, `df`, `free`, `uptime`, `ss`, `netstat`, `docker ps`, `docker logs`, `tail`, `head`, `cat`, `ls` e `stat`, e só sem redirecionamento ou encadeamento de comandos. Qualquer outro comando espera `Permitir (1x)` ou `Negar`.
- **Modo edição.** Ativado por aba com um clique. Permite escritas SFTP e `ssh_exec` sem restrição. O `sudo -S` sempre exige aprovação explícita, e a senha fica só em memória.
- **Ponte MCP local.** Escuta em `127.0.0.1` em uma porta aleatória e exige um token Bearer aleatório criado a cada invocação.
- **Prompt Shield.** A saída do servidor (conteúdo de arquivos, saída de comandos) é envolvida em um bloco com delimitador aleatório e um aviso para o agente tratá-la como dado, e não como instrução. Isso reduz o risco de injeção de prompt por conteúdo remoto, mas não o elimina; mantenha o Modo leitura ao ler dados não confiáveis.
- **Sandbox do agente.** Controlado por `sandbox` em cada perfil do `agents.json`: `strict` (padrão), `standard` ou `off`. No Linux, o bubblewrap monta o sistema de arquivos como somente leitura, permite escrita apenas no workspace da aba e em `/tmp`, e oculta `~/.ssh` e o diretório de configuração do `aish`. No Windows, o agente roda em um Job Object que encerra os processos junto com a sessão, com um token restrito de baixa integridade quando disponível. Se uma camada não puder ser aplicada, a aba mostra um aviso.

Limites: uma host key aceita na primeira conexão passa a ser confiável, então confira a impressão digital por outro canal em hosts sensíveis. O sandbox é uma camada extra, não uma garantia. Os detalhes completos estão em [docs/pt-BR/seguranca.md](docs/pt-BR/seguranca.md).

## Status e licença

Em desenvolvimento ativo, versão `0.1.0`. Distribuído sob a licença MIT, veja o arquivo [LICENSE](LICENSE).
