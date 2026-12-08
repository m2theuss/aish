# Design

## Context

Estado observado:
- `internal/ui/zoom.go` guarda o zoom em `termZoom` (atômico, 60 a 250, passo 10, padrão 100) e `zoomMetric` escala toda a interface. `AdjustZoom` e `ResetZoom` são chamados por `handleZoomInput` (atalhos e roda com Ctrl, na janela toda) e também em `terminal_view.go` (os mesmos atalhos com o terminal em foco).
- A barra superior (`layoutTabBar`, `app.go`) desenha à direita `zoom.hint` mais `zoom.level`; em janelas abaixo de `wideBarDp` (900 dp) só o nível. O texto é um `drawLabel` sem clique.
- `settings.json` existe e guarda só `{"language": ...}`. `i18n.SavePreference` o reescreve inteiro com `json.Marshal(settings{Language})`, e `LoadPreference` o lê na criação do `App`. Gravar zoom no mesmo arquivo sem cuidado apagaria o idioma, e o idioma apagaria o zoom.
- O seletor de sessões já tem um padrão de lista flutuante que fecha ao clicar fora (`layoutSwitcherList`) que o menu pode seguir.
- O teste de textos fixos (`TestNoDashesInFixedText`) proíbe `-`, `–`, `—`, `−` no catálogo.

## Goals / Non-Goals

**Goals:** barra só com o percentual clicável, menu pequeno, zoom salvo e restaurado, sem perder o idioma, sem mudar os atalhos.

**Non-Goals:** mudar limites ou passo do zoom, o terminal, a rolagem, as sessões de agente, ou guardar outras preferências.

## Decisions

- **Onde salvar:** o mesmo `settings.json`, campo `zoom` (inteiro). Alternativa descartada: arquivo separado, que espalharia preferências. Um pequeno pacote `internal/settings` (`Get`, `GetInt`, `Set`; fora de `internal/config` para o `i18n` poder usá-lo sem ciclo de importação) lê o arquivo como mapa de campos JSON, altera só a chave pedida e grava de forma atômica (arquivo temporário e renomear, modo 0600), preservando campos desconhecidos. `i18n.SavePreference` e `LoadPreference` passam a usá-lo ou a imitar a mesma preservação.
- **Restaurar:** `NewApp` chama o carregamento do zoom logo depois do idioma. Valor fora de 60 a 250, não inteiro, tipo errado, arquivo ausente ou JSON inválido dão 100%. Um valor inválido não é reescrito até o usuário mudar o zoom.
- **Quando salvar:** o `App` guarda o último zoom salvo; no fim de cada quadro, se `ZoomPercent()` difere, agenda uma gravação agrupada (espera 400 ms sem novas mudanças) em goroutine. Como o zoom muda por vários caminhos (`AdjustZoom` em três lugares), observar o valor evita tocar cada chamada e o terminal. Ao fechar o app, uma gravação pendente é concluída. Falha de gravação é ignorada em silêncio, como a do idioma, e o app continua.
- **Menu:** o percentual vira um botão (`widget.Clickable`) com o mesmo estilo discreto da barra. Clicar alterna `zoomMenu.open`. Aberto, uma caixa flutuante logo abaixo, alinhada à direita, mostra uma linha com o botão menos, o nível atual e o botão mais, e abaixo a opção `Voltar a 100%` (`zoom.menu.reset`). Os botões chamam `AdjustZoom(∓zoomStep)` e `ResetZoom()` e o menu continua aberto para ajustes repetidos; clicar fora fecha, como no seletor. Esc não fecha, para não disputar com o terminal e os agentes. Os símbolos menos e mais são desenhados como retângulos, não texto, para respeitar a regra de sem travessões do catálogo e do requisito de textos. Suposição registrada.
- **Barra sem atalhos:** o texto de `zoom.hint` e a regra de `wideBarDp` saem; o botão com o percentual aparece em qualquer largura. A chave `zoom.hint` é removida do catálogo nos dois idiomas, e `zoom.menu.reset` entra.
- **Limites e passo:** reaproveitam `zoomMin`, `zoomMax` e `zoomStep`.
- **Testes:** menu (abrir, mais, menos, 100%, fechar fora, limites), atalhos (`zoomKey`, `handleZoomInput` com Ctrl +, -, 0 e roda), salvar (valor, atomicidade, permissão, idioma preservado nos dois sentidos), restaurar (padrão, arquivo ausente, corrompido, valores inválidos 500, 10, "abc", negativo, decimal) e a barra sem `zoom.hint`.

## Risks / Trade-offs

- Dois escritores do mesmo arquivo (idioma e zoom): mitigado por leitura, mudança e gravação atômica sob um mutex do pacote; as duas são ações do usuário, quase nunca simultâneas.
- Zoom salvo muito alto numa tela pequena: a faixa de 60 a 250 já preserva o layout (requisito existente).
- Remover `zoom.hint` tira a pista visual dos atalhos; eles ficam documentados em `docs/usage.md`.

## Open Questions

- Nenhuma. Se preferir que o menu feche ao escolher uma opção, é uma linha.
