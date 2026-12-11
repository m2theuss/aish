# Uso

[English](../usage.md)

## Servidores

- **Adicionar:** `+ Adicionar Servidor`; informe nome, host, porta, usuário e autenticação.
- **Autenticação:** `Senha` (guardada no cofre do SO) ou `Chaves do sistema`, que tenta ssh-agent e `~/.ssh/id_ed25519`, `id_ecdsa`, `id_rsa`, nessa ordem. As chaves são lidas de `~/.ssh` no Linux e de `%USERPROFILE%\.ssh` no Windows; o ssh-agent é usado por `SSH_AUTH_SOCK` (o pipe do agente OpenSSH do Windows não é suportado). Chaves cifradas sem agent carregado são ignoradas. O campo opcional **Arquivo da chave privada** adiciona outro arquivo de chave (aceita `~` no início); ele é tentado antes das padrão e apenas o caminho é salvo em `servers.json`, nunca a chave.
- **Conectar:** duplo clique no servidor. Na primeira conexão, confirme a impressão digital da host key (TOFU).
- **Editar / Excluir:** botão direito no servidor. Excluir pede confirmação e remove a credencial armazenada.

## Terminal

- Zoom: `Ctrl +`, `Ctrl -`, `Ctrl 0` ou `Ctrl` + roda do mouse (60% a 250%). A barra superior mostra só o nível atual (por exemplo `160%`); clique nele para abrir um pequeno menu com um botão de menos, um de mais e `Voltar a 100%`. O menu fica aberto para ajustes repetidos e fecha ao clicar fora. O nível é salvo em `settings.json` na pasta de configuração do aish (só preferências, sem segredos) e restaurado ao abrir o app; arquivo ausente ou valor inválido começam em 100%.
- Copiar/colar: `Ctrl+Shift+C` / `Ctrl+Shift+V`.
- Idioma: seletor na barra superior (English / Português).

## Agentes CLI

Inicie a linha com `@<agente> <pedido>` (ou `@ <pedido>` para o agente padrão do servidor). Cada aba mostra **Modo leitura** (padrão) ou **Modo edição**; clique para alternar. Em Modo leitura, comandos fora da allowlist diagnóstica exigem aprovação com um clique.

## Erros de autenticação

Se nenhum método funcionar, a aba lista as fontes tentadas (ssh-agent, cada chave padrão) e o motivo de uma chave ter sido ignorada. Adicione uma senha ou carregue a chave no ssh-agent (`ssh-add`) e reconecte.

## Sessões de agente

- `@<agente> <pedido>` executa o agente com o pedido. `@<agente>` sozinho abre o agente como sessão interativa normal, sem argumento de prompt. Ao digitar `@`, os agentes configurados são listados; `Tab` completa o nome.
- **Suspender:** o botão `Suspender` pausa o agente em primeiro plano e devolve a aba ao shell SSH. A conexão SSH e a tela do agente são preservadas. No Linux o processo do agente é pausado (`SIGSTOP`); no Windows ele apenas é desanexado e continua rodando em segundo plano.
- **Seletor de sessões de agente:** quando a aba tem sessões de agente, o botão `Agentes: N` no canto da aba (ao lado do botão de modo Leitura/Edição) abre uma lista com todas as sessões de agente daquela conexão. Cada uma mostra a sua cor, o nome e o estado: ativa em verde, suspensa em amarelo. Passe o mouse sobre uma sessão para trocar o estado pelas ações: `Retomar` (suspensa) ou `Suspender` (ativa), e `Encerrar`; elas agem na hora. Com muitas sessões a lista rola na vertical; um nome que não cabe termina com `...` e o nome completo aparece em uma dica ao passar o mouse. Uma sessão nova sempre aparece na lista, mesmo com outras suspensas. Clique fora da lista para fechá-la. A sessão recebe o nome do agente; abrir o mesmo agente de novo na conexão numera o nome padrão (`agy`, `agy 1`, `agy 2`). **Renomear:** dê duplo clique no nome, na lista ou no rótulo com o nome da sessão em primeiro plano na barra da aba, digite o novo nome e pressione `Enter`; `Esc` ou um clique fora cancela sem fechar a sessão. Um nome vazio, ou já usado por outra sessão da mesma conexão (sem diferenciar maiúsculas), é recusado com uma mensagem e o campo continua aberto. Só o rótulo muda: o agente mantém o seu perfil. É possível suspender um agente e iniciar outro na mesma aba.
- **Parar / Ctrl+C:** `Parar` encerra o agente em primeiro plano. `Ctrl+C` é enviado ao agente; dois em até 2 segundos interrompem o agente e, se ele não sair, o encerram. Em todos os casos o terminal volta ao prompt SSH e o `@` volta a funcionar. Fechar a aba encerra todos os agentes dela.
- **Busca do executável:** o comando do agente é procurado no `PATH` do processo, depois no `PATH` do shell de login e em pastas comuns de instalação (`~/.local/bin`, `~/.claude/local`, `~/.npm-global/bin`, `~/.bun/bin`, `~/go/bin`, `/usr/local/bin`). Se não for encontrado, a mensagem mostra o nome do executável e como resolver (instalar ou definir o comando em `agents.json`).
- **Glifos:** símbolos, setas e caracteres de desenho de caixa usam fontes embutidas de fallback (DejaVu, licença Bitstream Vera) no Windows e no Linux; o texto comum não muda.

## Zoom e Sobre

- **Zoom:** `Ctrl` mais `+`, `Ctrl` mais `-`, `Ctrl` mais `0` (restaurar) e `Ctrl` mais roda do mouse mudam o mesmo zoom, que escala a interface inteira (abas, barra lateral, diálogos e terminal), de 60% a 250%. O nível na barra superior é clicável e abre o menu de zoom; ele é salvo em `settings.json` e restaurado ao abrir (100% se o arquivo não existir ou o valor for inválido).
- **Sobre:** o botão `Sobre` na barra superior mostra a logo, a versão e um link para a página do projeto, https://github.com/m2theuss/aish.

## Rolagem, colar e janelas pequenas

- **Histórico:** a roda do mouse rola o histórico da aba (shell ou agente), no Windows e no Linux. Enquanto você lê uma saída antiga, a saída nova não move o texto que você está lendo; digitar, enviar um comando ou rolar até o fim volta ao fim ao vivo e mantém todo o histórico. O mesmo vale para qualquer agente (Claude Code, Codex, Antigravity e outros), cujo histórico guarda as últimas 2000 linhas. Se o agente usa tela cheia (tela alternativa), a roda é enviada a ele como relatório de roda do mouse, ou como setas quando ele não pediu o mouse. Em programas de tela cheia (vim, htop, less) a roda não mexe no histórico do shell. Enquanto você arrasta uma seleção, levar o ponteiro acima ou abaixo do texto rola o histórico sozinho, mesmo com o ponteiro parado, e mais rápido quanto mais longe da borda ele estiver; soltar o botão, voltar o ponteiro para dentro ou chegar à linha mais antiga para a rolagem, e copiar leva a seleção inteira, inclusive as linhas que estavam fora da tela. A roda durante o arraste também estende a seleção. Nada disso acontece em programas de tela cheia. `Ctrl` mais roda muda o zoom, não a posição da rolagem.
- **Colar:** um único clique com o botão direito no terminal (quando não há seleção) ou `Ctrl+Shift+V` cola a área de transferência no shell ou no agente em foco, incluindo Claude Code e Antigravity. Com uma seleção, o clique direito a copia. Quando o programa habilitou a colagem entre colchetes (a maioria dos agentes e shells modernos), o texto vai como um único bloco: quebras de linha não executam comandos nem enviam o prompt antes da hora, e caracteres de controle do texto colado são removidos. A barra de composição do `@` mantém o comportamento próprio.
- **Colar imagem:** com um agente em primeiro plano, `Ctrl+Shift+V`, `Ctrl+V` ou o clique direito colam uma imagem da área de transferência quando ela tem um PNG ou JPEG e nenhum texto. A imagem é salva como arquivo na pasta `images` do workspace temporário da aba e o caminho dela é digitado no prompt do agente (sem `Enter`); caminho com espaços vai entre aspas duplas. A pasta é privada ao seu usuário e é apagada junto com a aba. Limite: 5 MiB por imagem; uma maior é recusada com uma mensagem que mostra o tamanho e o limite. Outros formatos (GIF, WebP, BMP) são recusados com uma mensagem. Se a área de transferência também tiver texto, o texto é colado como antes. Os avisos aparecem numa caixa pequena no canto inferior direito do terminal e somem depois de alguns segundos; nunca escrevem na tela do agente. Qual agente aceita caminho de imagem é definido por perfil em `agents.json` com `"image_paste": "path"` ou `"none"`. Um agente com `none` só mostra um aviso. Padrões: `claude`, `agy` e `gemini` usam `path`; `codex` e `opencode` usam `none` (ainda não confirmados); perfis criados por você usam `none`, a menos que você defina.
  - No Linux a imagem é lida com `wl-paste` (pacote `wl-clipboard`, Wayland) ou `xclip` (X11); instale um deles. No Windows não precisa de ferramenta extra (PNG e capturas de tela em bitmap são suportados). Colar imagem em um shell SSH comum só mostra um aviso.
  - Testado à mão com `claude` 2.1.337 e `agy` 1.5.25: os dois leem um PNG ou JPEG informado por caminho absoluto, inclusive com espaços quando entre aspas. O `gemini` tem leitura de imagem por caminho documentada, mas não foi testado aqui; `codex` e `opencode` não foram confirmados.
- **Janelas pequenas:** a janela tem tamanho mínimo e o terminal nunca tem menos de 40 colunas. Quando a janela é estreita demais para a barra lateral e o terminal lado a lado, a barra lateral recolhe sozinha (o botão `>>` a abre mesmo assim) e, se o terminal ainda não couber, ele rola na horizontal com `Shift` mais roda ou roda horizontal; uma barra fina embaixo mostra a posição. A barra superior mostra sempre só o nível do zoom, também em janelas estreitas.
