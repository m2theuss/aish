# Proposal

## Why

Três problemas atrapalham o uso diário do terminal: a roda do mouse não rola o histórico quando uma resposta é longa, o conteúdo da aba é espremido em janelas pequenas (colunas e textos quebram), e colar texto dentro de um agente (Claude Code, Antigravity e similares) com clique direito ou Ctrl+Shift+V não se comporta como colar de verdade, porque o texto vai ao PTY sem os marcadores de colagem entre colchetes e quebras de linha podem enviar o prompt antes da hora.

## What Changes

- **Rolagem:** a roda do mouse rola o histórico (scrollback) da tela em foco, shell ou agente, no Windows e no Linux. Em tela alternativa (vim, htop, less) o aish não rola o histórico e não interfere na aplicação. Voltar ao fim da saída (nova digitação, envio ou fim do histórico) preserva o histórico acumulado. Enquanto o usuário lê o histórico, saída nova não deve arrastar a visão.
- **Layout:** definir largura mínima para a barra lateral e para o terminal, tamanho mínimo da janela e comportamento abaixo do mínimo: a barra lateral recolhe automaticamente e, se ainda faltar espaço, o terminal mantém suas colunas mínimas e a área ganha rolagem horizontal em vez de comprimir ou quebrar o conteúdo.
- **Colar:** clique único do botão direito (sem seleção) e Ctrl+Shift+V colam o texto da área de transferência no shell ou no agente em foco. Quando o programa em foco habilitou a colagem entre colchetes (modo 2004), o aish envia o texto entre os marcadores de início e fim, e quebras de linha não executam nem enviam o prompt. Sem o modo, o texto segue como hoje.
- Documentação em português e inglês, e testes de rolagem, layout e colagem.
- Não altera: comportamento do gatilho `@`, sessões SSH, modo leitura e edição, TOFU e ponte MCP.

## Capabilities

### New Capabilities
- `terminal-scrollback-navigation`: rolagem do histórico com a roda do mouse, regras para tela alternativa e ancoragem da visão.
- `terminal-paste`: colar por clique direito e Ctrl+Shift+V no shell e nos agentes, com colagem entre colchetes.
- `responsive-layout`: larguras mínimas, recolhimento da barra lateral e rolagem horizontal em janelas pequenas.

### Modified Capabilities
<!-- Nenhum requisito de capacidade existente muda; o gatilho @ e as sessões continuam como estão. -->

## Impact

- `internal/terminal`: engine (leitura do modo de colagem entre colchetes, ancoragem do scroll ao receber saída nova).
- `internal/ui`: `terminal_view.go` (roda, clique direito, colar), `app.go` (largura da barra lateral, mínimos, rolagem horizontal), `window_gio.go` (tamanho mínimo da janela).
- Testes em `internal/terminal` e `internal/ui`; documentação em `docs/`, `docs/pt-BR/` e READMEs.
- Sem novas dependências.
