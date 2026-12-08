## 1. Infraestrutura de i18n

- [x] 1.1 Criar `internal/i18n` com catálogos en e pt-BR, `T()` com fallback para inglês e detecção de locale; verificar com `go test ./internal/i18n` (paridade de chaves, fallback, detecção).
- [x] 1.2 Persistir o idioma em `settings.json` e carregar na abertura; verificar com teste de ida e volta em diretório temporário.
- [x] 1.3 Migrar todos os textos de `internal/ui` para chaves i18n (incluindo erros de conexão e modais); verificar com teste que varre ausência de literais antigos ("Somente Leitura", "IA LOCAL", "prod nginx").
- [x] 1.4 Adicionar o seletor de idioma na barra superior com troca imediata; verificar com teste de estado e conferência manual com sessão aberta.

## 2. Autenticação SSH

- [x] 2.1 Adicionar `AuthMethod` `system_keys` ao catálogo, com `credential_ref` opcional e validação; verificar com testes de catálogo (novo método, compatibilidade com `password`/`private_key`).
- [x] 2.2 Tornar `ConnectConfig.Secret` opcional e montar agent + chaves padrão (ed25519, ecdsa, rsa) em `sshx`, pulando chaves cifradas sem passphrase; verificar com servidor SSH em memória, `HOME` temporário e agent em memória.
- [x] 2.3 Implementar `AuthError` estruturado e mensagens localizadas sem `attempted methods [none]`; verificar com teste do caso sem nenhum método.
- [x] 2.4 Garantir que TOFU continua aplicado nos novos caminhos; verificar com teste de host key desconhecida e alterada.
- [x] 2.5 Tratar servidores salvos sem credencial como `system_keys` em `connectLoop`; verificar com teste de sessão.

## 3. Interface

- [x] 3.1 Remover o campo de caminho de chave do formulário e adicionar o método "Chaves do sistema" ; verificar com teste de formulário e revisão visual.
- [x] 3.2 Trocar o placeholder do nome do servidor por exemplo profissional e renomear "IA local" para "Agente CLI"; revisar demais exemplos; verificar com teste de catálogo i18n.
- [x] 3.3 Renomear indicadores para "Modo leitura"/"Modo edição", sem `°`, com cores distintas; verificar com teste dos rótulos e das cores.
- [x] 3.4 Centralizar o nome do servidor ao lado do ícone de cor na aba, com truncamento; verificar visualmente em nomes curtos e longos.
- [x] 3.5 Implementar zoom (Ctrl +/-/0, Ctrl+roda), limites 8–28 Sp, dica e nível na barra superior, e recálculo de cols/rows com `window-change`; verificar com testes de limites e de redimensionamento.
- [x] 3.6 Adicionar "Excluir" ao menu do botão direito com modal de confirmação e limpeza do cofre; verificar com testes de confirmar, cancelar e credencial ausente.
- [x] 3.7 Exibir a logo como ícone no Windows (`.syso` gerado) e Linux (ícone da janela); verificar com build de ambos os alvos e inspeção do ícone.

## 4. Testes do gatilho @

- [x] 4.1 Ampliar testes de `internal/terminal` para o gatilho `@` (início de linha, tela alternativa, escape literal, cancelamento) e confirmar que independe do idioma; verificar com `go test ./internal/terminal`.

## 5. Documentação

- [x] 5.1 Reescrever `README.md` (EN) e criar `README.pt-BR.md`, removendo referência a `docs/demo.gif` inexistente e números não verificados; verificar por revisão e links funcionando.
- [x] 5.2 Criar `docs/` e `docs/pt-BR/` com instalação, uso, segurança e build de Windows e Linux; verificar executando os comandos de build documentados.
- [ ] 5.3 Rodar `go vet ./...`, `go test ./...` e `CGO_ENABLED=0 go build` para Windows e Linux; verificar saída limpa e tamanho do binário < 25 MB.
  - Resultado de 2026-12-07 (não concluída): `go vet ./...` e `go build ./...` limpos; build Linux (`CGO_ENABLED=1`, 20,2 MB) e Windows (`CGO_ENABLED=0`, 19,7 MB) compilam, ambos abaixo de 25 MB; todos os pacotes de teste passam, exceto `internal/ptyx`, onde `TestLocalPTYSpawnDirEnvANSIAndResize` falha por timeout de 10 s (a leitura do PTY nunca retorna EOF após o filho sair; falha pré-existente, `ptyx/pty.go` não foi alterado). O build Linux exige `CGO_ENABLED=1` (X11/Wayland), diferente do `CGO_ENABLED=0` previsto nesta tarefa.
