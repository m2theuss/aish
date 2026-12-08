# Uso

[English](../usage.md)

## Servidores

- **Adicionar:** `+ Adicionar Servidor`; informe nome, host, porta, usuário e autenticação.
- **Autenticação:** `Senha` (guardada no cofre do SO) ou `Chaves do sistema`, que tenta ssh-agent e `~/.ssh/id_ed25519`, `id_ecdsa`, `id_rsa`, nessa ordem. As chaves são lidas de `~/.ssh` no Linux e de `%USERPROFILE%\.ssh` no Windows; o ssh-agent é usado por `SSH_AUTH_SOCK` (o pipe do agente OpenSSH do Windows não é suportado). Chaves cifradas sem agent carregado são ignoradas. O campo opcional **Arquivo da chave privada** adiciona outro arquivo de chave (aceita `~` no início); ele é tentado antes das padrão e apenas o caminho é salvo em `servers.json`, nunca a chave.
- **Conectar:** duplo clique no servidor. Na primeira conexão, confirme a impressão digital da host key (TOFU).
- **Editar / Excluir:** botão direito no servidor. Excluir pede confirmação e remove a credencial armazenada.

## Terminal

- Zoom: `Ctrl +`, `Ctrl -`, `Ctrl 0` ou `Ctrl` + roda do mouse (60% a 250%). A dica e o nível atual aparecem na barra superior.
- Copiar/colar: `Ctrl+Shift+C` / `Ctrl+Shift+V`.
- Idioma: seletor na barra superior (English / Português).

## Agentes CLI

Inicie a linha com `@<agente> <pedido>` (ou `@ <pedido>` para o agente padrão do servidor). Cada aba mostra **Modo leitura** (padrão) ou **Modo edição**; clique para alternar. Em Modo leitura, comandos fora da allowlist diagnóstica exigem aprovação com um clique.

## Erros de autenticação

Se nenhum método funcionar, a aba lista as fontes tentadas (ssh-agent, cada chave padrão) e o motivo de uma chave ter sido ignorada. Adicione uma senha ou carregue a chave no ssh-agent (`ssh-add`) e reconecte.

## Sessões de agente

- `@<agente> <pedido>` executa o agente com o pedido. `@<agente>` sozinho abre o agente como sessão interativa normal, sem argumento de prompt. Ao digitar `@`, os agentes configurados são listados; `Tab` completa o nome.
- **Suspender:** o botão `Suspender` pausa o agente em primeiro plano e devolve a aba ao shell SSH. A conexão SSH e a tela do agente são preservadas. No Linux o processo do agente é pausado (`SIGSTOP`); no Windows ele apenas é desanexado e continua rodando em segundo plano.
- **Barra de agentes:** cada aba lista as sessões de agente da sua conexão (ativas ou suspensas) com `Retomar` e `Encerrar`. É possível suspender um agente e iniciar outro na mesma aba.
- **Parar / Ctrl+C:** `Parar` encerra o agente em primeiro plano. `Ctrl+C` é enviado ao agente; dois em até 2 segundos interrompem o agente e, se ele não sair, o encerram. Em todos os casos o terminal volta ao prompt SSH e o `@` volta a funcionar. Fechar a aba encerra todos os agentes dela.
- **Busca do executável:** o comando do agente é procurado no `PATH` do processo, depois no `PATH` do shell de login e em pastas comuns de instalação (`~/.local/bin`, `~/.claude/local`, `~/.npm-global/bin`, `~/.bun/bin`, `~/go/bin`, `/usr/local/bin`). Se não for encontrado, a mensagem mostra o nome do executável e como resolver (instalar ou definir o comando em `agents.json`).
- **Glifos:** símbolos, setas e caracteres de desenho de caixa usam fontes embutidas de fallback (DejaVu, licença Bitstream Vera) no Windows e no Linux; o texto comum não muda.

## Zoom e Sobre

- **Zoom:** `Ctrl` mais `+`, `Ctrl` mais `-`, `Ctrl` mais `0` (restaurar) e `Ctrl` mais roda do mouse mudam o mesmo zoom, que escala a interface inteira (abas, barra lateral, diálogos e terminal), de 60% a 250%.
- **Sobre:** o botão `Sobre` na barra superior mostra a logo, a versão e um link para a página do projeto, https://github.com/m2theuss/aish.
