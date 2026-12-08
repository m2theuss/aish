## Context

A UI Gio (`internal/ui`) tem textos fixos em português. A autenticação (`internal/sshx/client.go`, `buildAuthMethods`) só aceita `Secret` de senha ou chave privada e `Connect` valida o segredo antes de conectar; sem credencial, o handshake falha com `attempted methods [none]`. O catálogo (`internal/config/catalog.go`) conhece apenas `password` e `private_key`. O formulário (`internal/ui/modals.go`) pede um caminho de chave. O repositório não tem `package main`. Ver proposal.md para a motivação.

## Goals / Non-Goals

**Goals:**
- Textos centralizados e traduzíveis (en, pt-BR) com troca em tempo de execução.
- Autenticação automática por agent e chaves padrão, mantendo TOFU e cofre do SO.
- Testes automatizados nos quatro eixos e documentação bilíngue.

**Non-Goals:**
- Mais idiomas além de en/pt-BR; arquivos de tradução externos editáveis.
- Seletor de arquivo nativo para chaves.
- Alterar o modelo de segurança da ponte MCP.

## Decisions

1. **Pacote `internal/i18n` em Go puro**: catálogos como mapas embutidos (`map[Lang]map[Key]string`), função `T(key, args...)` com fallback para inglês. Alternativa `go-i18n`/gettext rejeitada: dependência e peso desnecessários para ~100 chaves. Idioma ativo guardado em `atomic` e lido a cada frame, permitindo troca imediata. Preferência em `settings.json` no diretório de configuração (sem segredos); detecção inicial por `LC_ALL`/`LANG`/`GetUserDefaultLocaleName`.
2. **Novo `AuthMethod` `system_keys`** no catálogo; `credential_ref` opcional para esse método (vazio nesse método). `ConnectConfig.Secret` passa a ser opcional: `Kind` vazio com `UseSystemKeys=true`. Validação de `Secret` só roda quando há segredo.
3. **Montagem de métodos de auth** em `sshx`: ordem agent → `id_ed25519` → `id_ecdsa` → `id_rsa`, usando `golang.org/x/crypto/ssh/agent` (Unix socket em `SSH_AUTH_SOCK`; no Windows, pipe `\\.\pipe\openssh-ssh-agent`, via `net`/`go-winio` somente se já disponível, senão apenas Unix e chaves). Arquivos lidos do `os.UserHomeDir()`, nunca copiados nem registrados em log; chaves cifradas sem passphrase são puladas e registradas como "exige passphrase" para a mensagem final. Todos os signers viram um único `ssh.PublicKeysCallback`, pois o servidor limita tentativas. Fallback de servidores já salvos sem credencial é tratado como `system_keys`.
4. **Erro claro**: `sshx` devolve `AuthError` estruturado (lista de fontes e razões); a UI o traduz via i18n. A string `attempted methods [none]` nunca é mostrada ao usuário.
5. **Zoom**: tamanho da fonte do terminal vira estado da aba/aplicação (`terminalFontSize` hoje é constante), faixa 8–28 Sp em passos de 1, atalhos Ctrl+`+`/`=`, Ctrl+`-`, Ctrl+`0` e Ctrl+roda. Tratar esses atalhos antes do envio de bytes ao PTY e recalcular cols/rows e enviar `window-change`. Dica e nível exibidos na barra superior.
6. **Modo leitura/edição**: apenas rótulos e cores (tokens `colReadOnly*` e `colWriteMode*`, garantindo contraste distinto); sem alterar a semântica de `Safety`.
7. **Excluir**: menu de contexto com Editar/Excluir e modal de confirmação; remoção do catálogo primeiro, depois do cofre, tolerando `not found`; sessões abertas desse servidor não são encerradas.
8. **Logo**: ícone do Windows via recurso `.syso` gerado a partir de `assets/aish-logo.png` no procedimento de build (documentado; `.syso` continua ignorado no git); no Linux, ícone da janela via Gio e arquivo `.desktop` documentado. Aba: layout `Flex` com `Alignment: Middle` e texto `Flexed` truncado.
9. **Testes**: pacote `i18n` (paridade de chaves, fallback, detecção), `ui` (rótulos, limites de zoom, ausência de campo de chave, fluxo de exclusão com lógica separada do desenho), `sshx` (servidor SSH em memória com `golang.org/x/crypto/ssh`, `HOME` temporário, agent em memória via `agent.NewKeyring`) e `terminal` (gatilho `@`, incluindo regressão dos textos traduzidos).
10. **Documentação**: `README.md` (EN) e `README.pt-BR.md` com links cruzados, mais `docs/{installation,usage,security,build}.md` e `docs/pt-BR/*.md`, em tom técnico, sem alegações não verificáveis (revisar tamanho de binário e demo inexistente).

## Risks / Trade-offs

- [Chaves padrão tentadas contra qualquer servidor vazam apenas assinaturas, mas expõem a identidade pública] → Só ocorre para servidores sem credencial ou com `system_keys`, nunca para os que usam senha.
- [Excesso de chaves no agent causa `Too many authentication failures`] → Um único callback ordenado e limite de tentativas; mensagem de erro orienta.
- [Mudança de rótulos quebra testes/textos antigos] → Atualizar testes existentes junto com os catálogos.
- [Zoom mal limitado distorce o layout] → Faixa fixa e testes dos limites.
- [Ausência de `main` no repositório] → Confirmar o ponto de entrada antes de implementar a etapa de build.

## Migration Plan

Entradas `private_key` e `password` continuam válidas; `servers.json` ganha o valor `system_keys` sem mudar a versão do esquema. A preferência de idioma é um arquivo novo e opcional. Reverter = remover `system_keys` do catálogo (leitores antigos o rejeitariam, então documentar).

## Open Questions

- Suporte ao pipe do OpenSSH Agent no Windows pode exigir dependência extra; decidir na implementação entre incluir ou documentar apenas Unix socket e chaves padrão.
