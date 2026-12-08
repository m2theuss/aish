# Design

## Context

Hoje `layoutAgentsBar` (`internal/ui/agentsbar.go`) desenha uma linha de 30 dp com um chip por sessão (nome, estado, botões), e `layoutActiveTabWorkspace` a empilha entre a barra da sessão e o terminal. `AgentInfo` traz ID, nome, suspensa e primeiro plano; `SuspendAgent`, `ResumeAgent` e `EndAgent` já fazem o trabalho e não mudam. A barra da sessão (`layoutSessionMicroBar`) tem a linha de informações e o botão de modo. Gio não tem componente de dica; é preciso desenhar a dica. Ver proposal.md.

## Goals / Non-Goals

**Goals:**
- Seletor no canto da barra da sessão, com lista flutuante que não empurra o terminal.
- Hover troca indicador por Retomar e Encerrar; lista rolável; nome truncado com dica.
- Testes para 1, 2 e 3 sessões, estado suspenso, hover e rolagem.

**Non-Goals:**
- Mudar a lógica de suspender, retomar, encerrar, o gatilho `@`, SSH, MCP ou a rolagem do terminal.
- Mudar o modo leitura e edição.
- Atalhos de teclado para trocar de sessão.

## Decisions

- **Posição:** botão do seletor na barra da sessão, antes do botão de modo, mostrando um ponto na cor da sessão em primeiro plano (ou cinza se nenhuma) e a contagem. A lista abre abaixo do botão, alinhada à direita, sobre o terminal (camada acima, como os modais), largura 320 dp (mínimo 200) e altura máxima de 8 itens (item de 30 dp), nunca maior que o espaço até o fim da janela. Alternativa descartada: painel que empurra o terminal, porque mexe nas colunas e na rolagem.
- **Fechar:** clique fora, o botão do seletor, ou Retomar; Encerrar e Suspender mantêm a lista aberta. Esc não fecha, porque Esc pertence ao agente.
- **Cor da sessão:** campo `Color` em `AgentInfo`, escolhido de uma paleta fixa de 8 cores pelo `ID` (`ID % 8`), estável na vida da sessão. Verde e amarelo ficam fora da paleta para não se confundir com o estado.
- **Item:** ponto de cor, nome (`@nome`) com `MaxLines 1` e `Truncator "..."`, e à direita o indicador (texto do estado, verde ou amarelo). Em hover do item, o indicador é substituído pelos botões Retomar (sessão suspensa) ou Suspender (sessão ativa), e Encerrar. Suspender hoje só existe na barra de agentes que sai, então passa para cá. O hover é lido com `pointer` sobre o item inteiro, de modo que os botões continuem clicáveis.
- **Dica:** quando o nome é truncado e o item está com hover, desenhar uma caixa pequena com o nome completo logo abaixo do item, na camada da lista, sem estourar a janela. Truncamento é detectado comparando a largura do texto medida com a largura disponível.
- **Rolagem:** `widget.List` vertical, com barra fina. Ao surgir uma sessão nova, a lista rola até ela se a lista estiver aberta; fechada, a próxima abertura já começa mostrando a sessão em primeiro plano.
- **Estado dos widgets:** reaproveitar o mapa `chips` de `tabUI` para os botões por sessão, e liberar entradas de sessões que saíram.
- **Textos novos:** `agent.switcher.count`, `agent.switcher.empty` (se necessário) e a dica, em `en` e `pt-BR`, sem travessões. Atualizar `agent.suspended` para não citar a barra de agentes.
- **Testes:** na `layout_test.go` e em novo `switcher_test.go`: modelo puro (`switcherRows`, altura da lista e rolagem, truncamento) em teste de unidade, e eventos de ponteiro com `input.Router` e render headless para hover e cliques.

- **Nome de exibição:** `AgentSession` ganha `DisplayName`, separado de `Name` (nome do perfil). `Name` continua sendo a chave de MCP, continuação da conversa e `ResetInvoked`; só `DisplayName` é mostrado (lista, dica, rótulo da barra, título da aba e os avisos de suspender e de fim do agente; o aviso de início "aish → @perfil" continua com o nome do perfil, pois mostra qual perfil foi invocado) e renomeado. `AgentInfo` expõe os dois.
- **Nome único:** função pura `uniqueAgentName(base, used)` sem diferenciar maiúsculas e minúsculas, que devolve `base` ou `base N` com o menor N livre. É chamada sob o lock da aba ao registrar a sessão, para duas aberturas simultâneas não receberem o mesmo nome.
- **Renomear:** `TabSession.RenameAgent(id, name)` valida (corta espaços, recusa vazio, recusa duplicado nas outras sessões da aba) e devolve um erro identificável; a interface mostra a mensagem. O mesmo nome da própria sessão é aceito.
- **Interface:** duplo clique detectado pelo `NumClicks` do clique no nome. Na lista, o `widget.Editor` ocupa o lugar do nome na linha (a linha continua com a altura fixa) com a mensagem de erro em vermelho abaixo ou no lugar do estado. Na barra da sessão, um rótulo novo com o nome da sessão em primeiro plano, ao lado do botão Agents, é editado no mesmo estilo. Só um campo de renomear fica aberto por aba. Enter confirma, Esc cancela e clicar fora cancela; o campo recebe o foco ao abrir e devolve o foco ao terminal ao fechar.
- **Esc:** continua pertencendo ao agente. Ele só cancela enquanto o campo de renomear tem o foco, e o terminal não recebe essa tecla.

## Risks / Trade-offs

- A lista flutuante cobre parte do terminal enquanto aberta; por isso fecha ao clicar fora.
- Dica própria exige medir texto; erro de medida pode mostrar a dica sem truncamento. Mitigação: testar com nomes curtos e longos.
- O rótulo novo na barra da sessão ocupa largura da linha de informações, que já trunca com reticências em janelas estreitas.
- Duas sessões do mesmo perfil continuam compartilhando o estado de continuação por perfil (comportamento existente, fora do escopo).
- A cor por `ID % 8` repete com mais de 8 sessões; aceitável, o nome identifica a sessão.
- Janelas pequenas: a lista usa o menor entre 320 dp e a largura da janela menos margens.

## Assumptions

- "Cor de cada uma" não existe hoje no modelo; foi definida como cor estável por sessão, da paleta acima.
- Retomar em sessão ativa não faz sentido (já está em primeiro plano); no lugar aparece Suspender, para a ação não se perder com a barra removida.
- Duplicado é comparado sem diferenciar maiúsculas e minúsculas e sem espaços nas pontas; não há limite de tamanho para o nome (a lista trunca).
- Clicar fora do campo de renomear cancela (não confirma).
- O seletor fica na barra da sessão, e não em um novo canto da janela, para não reduzir o espaço do terminal.
