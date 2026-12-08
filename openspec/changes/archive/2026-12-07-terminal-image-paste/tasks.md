# Tasks

## 1. Investigação e matriz de agentes

- [x] 1.1 Confirmar na prática, com os binários disponíveis (`claude`, `agy`, e `codex`, `gemini`, `opencode` se instalados), se cada agente aceita imagem por caminho de arquivo colado no prompt, em quais formatos e se aspas no caminho funcionam, e registrar o resultado na matriz do `design.md` marcando o que não pôde ser confirmado
- [x] 1.2 Definir o padrão `image_paste` de cada preset a partir da matriz confirmada e registrar a decisão no `design.md`

## 2. Perfil e workspace

- [x] 2.1 Adicionar `image_paste` (`path` ou `none`) a `CLIProfile` com validação, padrão por preset e `none` para perfis personalizados, com testes
- [x] 2.2 Criar o diretório `images/` (0700) no workspace da aba sob demanda e uma função que grava a imagem com nome único, `O_EXCL` e modo 0600, removendo o arquivo em caso de falha, com testes de criação, permissão, nomes distintos e limpeza ao fechar a aba

## 3. Leitura da área de transferência

- [x] 3.1 Criar `internal/clipimage` com a interface do leitor, os tipos de erro, a detecção PNG e JPEG pelos bytes, o limite de 5 MiB e o tempo limite, com testes
- [x] 3.2 Implementar o leitor Linux com `wl-paste` e `xclip` (escolha por sessão, fallback entre as duas, mensagem de ferramenta ausente), testado com scripts falsos no `PATH`
- [x] 3.3 Implementar o leitor Windows com chamadas nativas sem CGO (PNG registrado e DIB convertido para PNG) e a conversão de DIB como função pura testada no Linux, e confirmar que o build Windows compila

## 4. Fluxo de colagem e avisos

- [x] 4.1 Ao colar (Ctrl+Shift+V, Ctrl+V e clique direito), consultar a imagem em goroutine em paralelo ao pedido de texto atual, sem colar nada quando há texto ou não há imagem
- [x] 4.2 Com imagem aceita, gravar o arquivo e inserir o caminho (aspas se houver espaço) com `PasteBytes` e o modo de colagem entre colchetes do agente, sem Enter
- [x] 4.3 Implementar o aviso transitório no canto do terminal (agente sem suporte, limite com tamanho e limite, formato, ferramenta ausente, falha ao salvar, sem agente) sem escrever na tela nem na entrada do agente
- [x] 4.4 Adicionar os textos `agent.imagepaste.*` ao catálogo i18n em inglês e português, sem travessões

## 5. Documentação

- [x] 5.1 Atualizar `docs/usage.md` e `docs/pt-BR/uso.md` (colar imagem, formatos, limite, ferramentas no Linux, campo `image_paste` e a matriz de agentes) e os documentos que descrevem `agents.json`

## 6. Testes e verificação

- [x] 6.1 Testes de fluxo com leitor falso: imagem PNG e JPEG coladas chegam ao agente de teste como caminho, agente `none` só avisa, limite de 5 MiB, formato não suportado, texto vence imagem, imagem sem agente, aviso não escreve na tela do agente
- [x] 6.2 Testes de limpeza: arquivos removidos ao fechar a aba, falha de gravação sem arquivo parcial, vários arquivos distintos
- [x] 6.3 Confirmar que o gatilho `@`, a ponte MCP, a rolagem, o seletor de sessões e o modo leitura e edição seguem iguais, rodar `go vet ./...`, `go build ./...`, build Linux (`CGO_ENABLED=1`), build Windows e `go test -count=1 -timeout 120s ./...`, e registrar o resultado, incluindo a falha prévia de `internal/ptyx`

Resultado da verificação (6.3): `go vet ./...`, `go build ./...`, build Linux e `GOOS=windows CGO_ENABLED=0 go build ./...` passam; `go test ./...` passa em todos os pacotes exceto `internal/ptyx` (`TestLocalPTYSpawnDirEnvANSIAndResize`, falha prévia e conhecida, `ptyx/pty.go` não foi alterado). Gatilho `@`, ponte MCP, rolagem e seletor de sessões não foram tocados: os testes deles seguem verdes.
