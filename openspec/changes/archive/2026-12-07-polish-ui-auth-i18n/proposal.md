## Why

O aish já cumpre o fluxo central (SSH + gatilho `@`), mas a experiência ainda tem arestas: textos fixos em português, rótulos pouco claros, zoom quebrado, campo de chave com caminho de Windows, logo ausente no build e falha `attempted methods [none]` quando o servidor não tem credencial salva. Falta também cobertura de testes para UI/i18n/auth/gatilho e documentação bilíngue.

## What Changes

- **UI/textos**: logo exibida nos builds Windows e Linux (ícone do executável/janela); nome do servidor centralizado ao lado do ícone de cor na aba; zoom por atalho corrigido, com dica visível na barra superior e limites mín./máx.; rótulos "Modo leitura" / "Modo edição" com cores distintas e sem o símbolo `°`; exemplo "prod nginx 01" substituído por um exemplo profissional; "IA local" renomeado para "Agente CLI"; revisão dos textos de exemplo.
- **Formulário de servidor**: remover o campo "caminho da chave" (com caminho de Windows). Nova opção de autenticação "Chaves do sistema" (chaves padrão + ssh-agent). **BREAKING** para a criação de novos servidores do tipo chave privada por caminho: o fluxo deixa de existir na UI; entradas `private_key` já salvas continuam funcionando.
- **Menu do botão direito**: adicionar "Excluir" com confirmação (remove entrada do catálogo e a credencial no cofre).
- **i18n**: inglês e português (Brasil), seletor de idioma no topo, preferência persistida.
- **Autenticação SSH**: sem senha/chave salva no aish, tentar `~/.ssh/id_ed25519`, `id_ecdsa`, `id_rsa` e o ssh-agent antes de falhar; manter TOFU; erro claro listando o que foi tentado.
- **Testes e docs**: testes automatizados de UI, i18n, autenticação e gatilho `@`; documentação PT/EN (README, instalação, uso, segurança, build Windows/Linux).

## Capabilities

### New Capabilities
- `ui-localization`: idiomas suportados, seletor, persistência e fallback de textos.
- `ui-workspace-polish`: logo, aba, zoom, rótulos de modo e cores, menu de contexto do servidor.

### Modified Capabilities
- `ssh-session-and-terminal`: autenticação automática por chaves padrão e ssh-agent, com erro claro.
- `vault-and-server-catalog`: novo método "chaves do sistema", formulário sem caminho de chave, exclusão com confirmação.

## Impact

- Código: `internal/sshx/client.go` (métodos de auth), `internal/config/catalog.go` (novo `AuthMethod`), `internal/ui/{app,modals,session,terminal_view,theme}.go`, novo pacote `internal/i18n`, `go.mod` (cliente de agent vem de `golang.org/x/crypto/ssh/agent`, já na dependência existente).
- Build: recurso de ícone do Windows (`.syso`, hoje ignorado no git, gerado no build) e ícone da janela no Linux.
- Docs: `README.md`, `README.pt-BR.md`, `docs/`.
- Observação: o repositório não contém o `package main`; o ajuste de ícone/build assume que o ponto de entrada é adicionado ou localizado na etapa de implementação.
