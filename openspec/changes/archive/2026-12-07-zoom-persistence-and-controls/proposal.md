# Proposal

## Why

A barra superior mostra o texto de atalhos de zoom junto do nível (`Zoom: Ctrl mais, Ctrl menos, Ctrl 0  160%`), que ocupa espaço e some em janelas estreitas (`wideBarDp`). Também não há como mudar o zoom com o mouse sem a roda, e o nível se perde ao fechar: o app sempre abre em 100% (`termZoom` só vive em memória, em `internal/ui/zoom.go`).

## What Changes

- **Controle simplificado:** a barra mostra só o percentual atual (por exemplo `160%`), em qualquer largura. Clicar nele abre um pequeno menu com os botões menos e mais (passo de 10%, mesmos limites de 60% a 250%) e uma opção para voltar a 100%. Clicar fora fecha o menu.
- **Atalhos:** o texto de atalhos sai da barra e a chave `zoom.hint` sai do catálogo. `Ctrl +`, `Ctrl -`, `Ctrl 0` e `Ctrl` com a roda continuam funcionando como hoje.
- **Persistência:** o nível de zoom é salvo no `settings.json` da pasta de configuração do aish (o mesmo arquivo do idioma), sem segredos, e restaurado ao abrir o app. Arquivo ausente, ilegível ou valor inválido (fora de 60% a 250%, não numérico) usam 100%.
- **Gravação sem perder campos:** hoje `i18n.SavePreference` reescreve o arquivo inteiro só com o idioma; passa a preservar os demais campos, para zoom e idioma não se apagarem.
- **Textos** em português e inglês no catálogo, sem travessões; os símbolos menos e mais do menu são desenhados como formas, não texto.
- Docs em português e inglês.
- Não muda: o terminal, a rolagem e as sessões de agente (os atalhos de zoom já tratados dentro do terminal continuam chamando a mesma função de zoom).

## Capabilities

### New Capabilities
- `zoom-persistence`: salvar e restaurar o nível de zoom no `settings.json`, com valor padrão e validação.

### Modified Capabilities
- `ui-workspace-polish`: o requisito de zoom troca "mostrando a dica dos atalhos e o nível atual" por o nível atual clicável com menu, sem a dica.

## Impact

- Código: `internal/ui/app.go` (barra superior, menu, gravação), `internal/ui/zoom.go`, `internal/ui/responsive.go` (remover `wideBarDp` se ficar sem uso), `internal/config` ou `internal/i18n` (leitura e gravação do `settings.json`), `internal/i18n/catalog.go`.
- Testes: menu, atalhos, salvar e restaurar, valor inválido, idioma preservado.
- Docs: `docs/usage.md`, `docs/pt-BR/uso.md`.
