# aish

**`aish`** (AI + SSH) é um cliente SSH desktop leve, com gatilhos `@` inline para agentes CLI locais. Escrito em Go (`1.25.1`) com interface Gio acelerada por GPU (sem navegador/WebView embutido) e zero instalação nos servidores remotos.

[English](README.md) · [Instalação](docs/pt-BR/instalacao.md) · [Uso](docs/pt-BR/uso.md) · [Segurança](docs/pt-BR/seguranca.md) · [Build](docs/pt-BR/build.md)

## Recursos

- **Interface escura minimalista:** abas coloridas por servidor, barra lateral com filtro, duplo clique para conectar, botão direito para Editar/Excluir (com confirmação), zoom do terminal por atalho.
- **Idiomas:** inglês e português (Brasil), com seletor na barra superior; a escolha fica em `settings.json`.
- **Autenticação SSH:** senha ou "Chaves do sistema" (ssh-agent mais `~/.ssh/id_ed25519`, `id_ecdsa`, `id_rsa`). A verificação TOFU de host key vale para todos os métodos.
- **Zero footprint remoto:** apenas SSH e SFTP padrão, em uma única conexão; nada é instalado no servidor.
- **Cofre nativo do SO:** senhas ficam no Win32 Credential Manager ou no Secret Service (Linux); `servers.json` guarda só metadados.
- **Sessões de agente:** `@<agente>` abre um agente interativo, `Suspender` libera a aba mantendo a conexão SSH e o agente, um seletor de sessões no canto da aba retoma ou encerra cada sessão e `Ctrl+C` duas vezes encerra um agente que não responde. Veja [uso](docs/pt-BR/uso.md).
- **Gatilho `@`:** `@<agente> <pedido>` no início da linha executa o agente CLI local em um PTY, na mesma aba, e volta ao prompt SSH ao terminar.
- **Ponte MCP efêmera:** servidor MCP em memória (`127.0.0.1` + token Bearer) e workspace temporário por aba com `CLAUDE.md`, `GEMINI.md` e `AGENTS.md`.

## Modos de segurança

Cada aba começa em **Modo leitura**:

1. Leituras SFTP são permitidas, com janelas limitadas de linhas.
2. Escritas SFTP ficam bloqueadas até alternar para **Modo edição**.
3. Em Modo leitura, comandos da allowlist diagnóstica (`journalctl`, `systemctl status`, `ps`, `df`, `free`, `uptime`, `ss`, `netstat`, `docker ps`, `docker logs`, `tail`, `head`, `cat`, `ls`, `stat`, sem encadeamento ou redirecionamento) rodam direto; os demais pedem confirmação com **Permitir (1x)** / **Negar**.
4. `sudo -S` só é permitido em Modo edição, após aprovação explícita, com senha apenas em memória.

## Arquitetura

Pacotes em `internal/`: `config`, `vault`, `sshx`, `terminal`, `ptyx`, `mcpbridge`, `ui` e `i18n`. Detalhes em [docs/pt-BR/uso.md](docs/pt-BR/uso.md) e no código.

## Build e testes

Go `1.25.1+`. O build do Linux exige `CGO_ENABLED=1` e pacotes de sistema; o do Windows não precisa de toolchain C. Comandos exatos, nomes de pacotes, o ícone e os testes estão em [docs/pt-BR/build.md](docs/pt-BR/build.md).

## Status

Em desenvolvimento (`v0.1.0`). Este projeto usa a licença MIT, veja o arquivo [LICENSE](LICENSE).
