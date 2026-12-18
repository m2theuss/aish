# Design

## Context

Veja `proposal.md` (Why). Estado atual relevante:

- `internal/ui/terminal_view.go`, `handlePointer` / `pointer.Scroll`: depois de `Ctrl` (zoom) e `Shift`/horizontal, `wheelLines(e.Scroll.Y)` serve só de gate (`n != 0`); o passo real vem de `historyWheelLines`, que devolve sempre ±1. O mesmo valor vai para `tab.WheelToAgent(...)` (agente em tela alternativa: relatórios de roda ou setas) e, se o agente não aceitou, para `tab.ViewEngine().ScrollLines(...)` (histórico do shell ou do agente em tela normal; `ViewEngine` devolve o engine em primeiro plano).
- O zoom já tem o padrão completo que este controle precisa: valor global atômico (`zoom.go`), botão na barra + popup com backdrop clicável e botões de glifo `−`/`+` desenhados como formas (`zoommenu.go`), gravação agrupada com `time.AfterFunc(zoomSaveDelay)` vigiada uma vez por quadro (`trackZoom`) e gravação final no fechamento (`FlushZoom`, chamado em `window_gio.go`).
- `internal/settings` oferece `GetInt`/`Set` (gravação atômica, mantém chaves desconhecidas).
- O menu de zoom não trata `Esc`. O terminal registra filtro de `Esc` no seu `focusTag`, então um `Esc` sem foco próprio do popup iria para o shell.
- A barra superior em `app.go` monta: abas (Rigid) → espaçador `Flexed(1)` → zoom → Sobre → idioma.

## Goals / Non-Goals

**Goals:**
- Passo de roda configurável no caminho de histórico, com o mínimo de código novo, reaproveitando o padrão do zoom.
- Fechar com `Esc` sem vazar o `Esc` para o programa em foco.

**Non-Goals:**
- Atalho de teclado para mudar o valor, ou campo de texto livre.
- Mudar a velocidade da rolagem automática no arraste, a rolagem horizontal (`wheelLines`/`hScrollStep`) ou o zoom.
- Aplicar o multiplicador a agentes em tela cheia.
- Tratar deltas de touchpad de forma proporcional (continua 1 evento = 1 passo).
- Adicionar `Esc` ao menu de zoom existente (fica como está).

## Decisions

### D1. Valor global atômico, como o zoom
`wheelStep atomic.Int32` em `internal/ui/wheelstep.go`, com `WheelStep()`, `SetWheelStep(n)` (que limita a 1..10) e constantes `wheelStepMin = 1`, `wheelStepMax = 10`, `wheelStepDefault = 1`. `historyWheelLines` é chamada em `handlePointer` sem acesso ao `App`, e o zoom já resolve o mesmo problema assim.
*Alternativa:* guardar no `App` e passar ao `TerminalView` — exigiria encadear o valor por várias camadas sem ganho.

### D2. Separar passo do histórico e passo do agente
`historyWheelLines(dy)` passa a devolver `sinal(dy) * WheelStep()`. Em `handlePointer`, `WheelToAgent` recebe um novo `wheelDirection(dy)` (±1, a lógica atual de `historyWheelLines`), e `ScrollLines` recebe `historyWheelLines(dy)`. Assim agentes em tela cheia continuam com 1 passo (decisão proposta no `change.txt`: 10 setas por giro fariam o Claude Code pular conteúdo), e o shell e os agentes em tela normal (que rolam pelo engine local) usam N.
*Alternativa:* aplicar N também ao agente — rejeitada pelo motivo acima.
*Nota:* o seletor `WheelToAgent` é o único ponto que distingue "agente em tela cheia"; o agente em tela normal já cai em `ScrollLines` e ganha N — coerente com "N vale para histórico".

### D3. Persistência copiando o padrão do zoom
Chave `wheelLines` no `settings.json`. `loadSavedWheelStep(dir)` valida 1..10 e devolve 1 caso contrário; `restoreWheelStep()` chamado junto de `restoreZoom()` no construtor do `App`; `trackWheelStep()` por quadro com `time.AfterFunc(zoomSaveDelay, a.FlushWheelStep)`; `FlushWheelStep()` também chamado em `window_gio.go` ao fechar. Estrutura `wheelPersist` igual a `zoomPersist`.
*Alternativa:* gravar imediatamente a cada clique — simples, mas grava várias vezes em cliques rápidos e foge do padrão já especificado para o zoom. *Alternativa 2:* generalizar `zoomPersist` num tipo genérico — melhor a longo prazo, mas mexe em código testado do zoom; fica fora desta change.

### D4. Botão e popup reaproveitando o menu de zoom
`wheelMenuUI { open bool; levelBtn, minusBtn, plusBtn, backdrop widget.Clickable; focusTag int; rect image.Rectangle }`. `layoutWheelStepButton` usa `drawFlatButton` com o texto `↕ N` (estilo idêntico ao botão de zoom, fundo `colBgHover` quando aberto). `wheelMenuState(gtx)` trata cliques uma vez por quadro, antes do desenho (como `zoomMenuState`). `layoutWheelMenu(gtx, barH)` desenha backdrop + cartão com `zoomGlyphButton` para `−`/`+` e o número no meio. Sem botão de "reset" (não pedido). O texto `↕ %d` vai para o catálogo i18n (`wheel.level`, igual em EN e PT-BR), mantendo o padrão de `zoom.level`.
Os dois popups são mutuamente exclusivos: abrir um fecha o outro, para não empilhar backdrops.

### D5. Posição do popup: alinhado à direita, abaixo da barra
Mesma regra do menu de zoom: `x = largura − w − 8dp`, limitado a `x ≥ 0`; `y = barH + 2dp`. Largura menor que a do zoom (~120dp: dois botões de 30dp, número e margens). É a solução mais simples (ponto em aberto do `change.txt`), não depende da posição medida do botão e já é comprovadamente válida de 640×420 a 1920×1080 em zoom de 60% a 250% pelo teste do zoom. O cartão fica perto do botão porque os controles estão sempre colados à direita (espaçador `Flexed`).
*Alternativa:* ancorar sob o botão — exige medir a posição do botão no quadro anterior; sem ganho visível.
Na janela mínima, a barra com 4 controles à direita foi conferida em `responsive.go`: não existe regra de recolher controles da barra; o botão novo tem largura fixa pequena (`↕ 10` com padding de 8dp), e um teste de layout na largura mínima confirma que nada se sobrepõe.

### D6. Esc pelo foco do popup
Ao abrir, o popup executa `key.FocusCmd{Tag: &m.focusTag}` e registra `event.Op` + `key.Filter{Focus: &m.focusTag, Name: key.NameEscape}`; ao ler o `Esc`, fecha. Ao fechar (Esc, clique fora ou clique no botão `↕ N`), chama `RequestFocus()` no `TerminalView` da aba ativa, devolvendo o teclado ao terminal no quadro seguinte. Como o foco está no popup, o `Esc` nunca chega ao filtro do terminal.
*Alternativa:* filtro de `Esc` sem foco — no Gio, o terminal focado consome o `Esc` antes.

## Risks / Trade-offs

- [Teste existente `TestShellWheelBehaviorIsUnchangedByAgentSupport` e `TestWheelDuringDragExtendsTheSelection` assumem 1 linha por giro] → eles rodam com o valor padrão; os testes novos que mudam o valor restauram o padrão em `t.Cleanup` (como `ResetZoom`), para não vazar estado global entre testes.
- [Valor global compartilhado entre testes paralelos] → os testes de `internal/ui` não usam `t.Parallel()` para esse estado; manter assim.
- [Barra superior mais cheia em janela estreita com muitas abas] → o controle tem largura fixa pequena; risco já existente para zoom/Sobre/idioma, sem regra nova.
- [Popup de zoom e de roda abertos juntos] → abrir um fecha o outro (D4).
- [Usuários de touchpad recebem N linhas por evento, e touchpads geram muitos eventos] → padrão 1 mantém o comportamento atual; quem aumentar o valor escolhe isso conscientemente.

## Migration Plan

Sem migração: campo novo opcional no `settings.json`; ausência = 1 = comportamento atual. Rollback = reverter o commit; o campo extra é ignorado por versões anteriores (o pacote `settings` preserva chaves desconhecidas).
