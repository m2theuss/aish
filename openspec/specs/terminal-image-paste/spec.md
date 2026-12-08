# terminal-image-paste Specification

## Purpose

Define como o aish cola uma imagem PNG ou JPEG da área de transferência em uma sessão de agente local, salvando-a em um arquivo temporário do workspace da aba e inserindo o caminho no prompt quando o agente aceita essa forma.

## Requirements

### Requirement: Paste an image into an agent session as a file path
Com uma sessão de agente em primeiro plano, colar (Ctrl+Shift+V, ou clique direito sem seleção) com uma imagem PNG ou JPEG na área de transferência e sem texto SHALL salvar a imagem em um arquivo no diretório `images/` do workspace efêmero da aba e SHALL inserir o caminho absoluto desse arquivo no prompt do agente, como colagem de texto, sem enviar Enter. O arquivo SHALL ter a extensão do formato real (`.png` ou `.jpg`) e um nome único.

#### Scenario: Captura de tela no Claude Code
- **WHEN** o usuário tira uma captura de tela e cola em uma sessão `claude` em primeiro plano
- **THEN** um arquivo `.png` é criado em `images/` do workspace da aba e o caminho dele aparece no prompt do agente, sem ser enviado

#### Scenario: Duas colagens seguidas
- **WHEN** o usuário cola duas imagens
- **THEN** dois arquivos distintos são criados e cada caminho é inserido uma vez

### Requirement: Agent capability declared per profile
Cada perfil de agente e o bloco `fallback` em `agents.json` SHALL declarar `image_paste` (`path` ou `none`), sem mapa fixo de nomes no código. Perfis personalizados ou binários resolvidos por fallback (`GetOrFallback`) sem `image_paste` explícito SHALL usar o modo do `fallback` (padrão `path`), enquanto `none` bloqueia a colagem de imagem. Valores desconhecidos SHALL tornar o perfil inválido.

#### Scenario: Agente genérico ou fallback aceita colagem de imagem no workspace
- **WHEN** o usuário cola uma imagem PNG ou JPEG em um agente genérico invocado via `@qualquer-cli` (ou perfil customizado sem bloqueio `none`)
- **THEN** a imagem é salva em `images/` no workspace da aba e seu caminho é inserido no prompt do agente

#### Scenario: Agente que não aceita imagem por caminho
- **WHEN** o usuário cola uma imagem em uma sessão cujo perfil declara `image_paste` igual a `none`
- **THEN** nenhum arquivo é criado, nada é inserido no prompt e um aviso informa que o agente não aceita imagem colada

#### Scenario: Valor inválido
- **WHEN** um perfil ou o bloco `fallback` declara `image_paste` com um valor desconhecido
- **THEN** a validação do perfil o recusa com uma mensagem que cita o valor

### Requirement: Size limit and supported formats
O aish SHALL aceitar imagens PNG e JPEG de até 5 MiB. Uma imagem maior SHALL ser recusada com uma mensagem que informa o tamanho da imagem e o limite, sem criar arquivo. Qualquer outro formato SHALL ser recusado com uma mensagem de formato não suportado que lista PNG e JPEG.

#### Scenario: Imagem acima do limite
- **WHEN** a imagem da área de transferência tem 7 MiB
- **THEN** a mensagem diz que a imagem tem 7 MiB e o limite é 5 MiB, e nenhum arquivo é criado

#### Scenario: Formato não suportado
- **WHEN** a área de transferência tem uma imagem GIF ou WebP
- **THEN** a mensagem de formato não suportado aparece e nada é colado

### Requirement: Clipboard differences between Windows and Linux
No Windows o aish SHALL ler a imagem da área de transferência nativa, aceitando o formato PNG registrado ou a imagem bitmap (DIB), que SHALL ser convertida para PNG. No Linux o aish SHALL usar `wl-paste` em sessões Wayland ou `xclip` em sessões X11 e, se a ferramenta da sessão não existir, SHALL tentar a outra. Se nenhuma existir, SHALL mostrar uma mensagem que diz qual instalar. A leitura SHALL ocorrer fora da thread de desenho da interface.

#### Scenario: Linux sem ferramenta
- **WHEN** não há `wl-paste` nem `xclip` e o usuário cola
- **THEN** a mensagem pede para instalar `wl-clipboard` ou `xclip` e o terminal continua respondendo

#### Scenario: Imagem copiada no Windows
- **WHEN** a área de transferência do Windows tem apenas uma imagem bitmap
- **THEN** ela é convertida para PNG, salva e o caminho é inserido no prompt

### Requirement: Warnings appear in the session without touching the agent screen
Avisos de colagem de imagem (agente sem suporte, limite, formato, ferramenta ausente, falha ao salvar) SHALL aparecer como um aviso transitório sobre o terminal da aba, sem escrever na tela nem na entrada do agente, e SHALL desaparecer sozinhos.

#### Scenario: Aviso não altera o agente
- **WHEN** a colagem é recusada
- **THEN** o aviso aparece, o agente não recebe nenhum byte e o conteúdo da tela do agente permanece igual

### Requirement: Temporary files are private and cleaned up
Os arquivos de imagem SHALL ser criados no workspace efêmero da aba, em `images/`, com permissão restrita ao usuário. Um arquivo cuja gravação falhe SHALL ser removido. Ao fechar a aba, o workspace inteiro, incluindo `images/`, SHALL ser removido.

#### Scenario: Fechar a aba
- **WHEN** a aba é fechada depois de colar duas imagens
- **THEN** os arquivos e o diretório do workspace não existem mais

#### Scenario: Falha ao gravar
- **WHEN** a gravação do arquivo falha
- **THEN** nenhum arquivo parcial permanece e nada é inserido no prompt

### Requirement: Text paste and other behavior unchanged
Quando a área de transferência tiver texto, mesmo com imagem, o aish SHALL colar o texto como hoje. Colar no shell SSH, na barra de composição do `@` e em um agente com texto SHALL permanecer inalterado. Com uma imagem e sem agente em primeiro plano, o aish SHALL mostrar um aviso de que a colagem de imagem vale para sessões de agente. O gatilho `@`, a ponte MCP, a rolagem do terminal, o seletor de sessões e o modo leitura e edição SHALL permanecer inalterados.

#### Scenario: Texto e imagem juntos
- **WHEN** a área de transferência tem texto e uma imagem
- **THEN** o texto é colado e nenhum arquivo é criado

#### Scenario: Imagem no shell
- **WHEN** o usuário cola uma imagem sem agente em primeiro plano
- **THEN** o aviso diz que a colagem de imagem vale para sessões de agente e nada é enviado ao shell
