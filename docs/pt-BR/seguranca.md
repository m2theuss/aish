# Segurança

[English](../security.md)

- **Sem footprint remoto:** apenas SSH e SFTP padrão; nada é instalado nos servidores.
- **Segredos:** senhas ficam somente no cofre do SO (Win32 Credential Manager / Secret Service). `servers.json` guarda metadados e referências opacas. "Chaves do sistema" não guarda segredo; chaves privadas são lidas de `~/.ssh` em memória e nunca copiadas.
- **Host keys:** confiança na primeira conexão com `known_hosts`; uma chave alterada exige substituição explícita. Vale para todos os métodos de autenticação.
- **Modo leitura por padrão:** escritas SFTP bloqueadas; só a allowlist diagnóstica roda sem confirmação; o restante exige aprovação com um clique. O Modo edição é ativado por aba.
- **Ponte MCP:** escuta em `127.0.0.1` em uma porta aleatória e exige um token Bearer aleatório criado a cada invocação. O workspace temporário da aba é apagado ao fechá-la.
- **Prompt Shield:** a saída do servidor (resultados de `sftp_read`, `sftp_tail` e `ssh_exec`) é envolvida em um bloco com delimitador aleatório e um aviso para o agente tratá-la como dado não confiável. Isso reduz o risco de injeção de prompt por conteúdo remoto, mas não o elimina.
- **Sandbox do agente:** o campo `sandbox` de cada perfil em `agents.json` aceita `strict` (padrão), `standard` ou `off`. No Linux, com o `bwrap` (bubblewrap) instalado, o sistema de arquivos fica somente leitura, a escrita é permitida só no workspace da aba e em `/tmp`, e `~/.ssh` e o diretório de configuração do aish ficam ocultos. O `strict` também isola os namespaces de PID e IPC. No Windows, o agente roda em um Job Object que encerra os processos junto com a sessão, mais um token restrito de baixa integridade quando disponível. Um perfil também pode listar `writable_dirs` em `agents.json` (por exemplo `[".config/meuagente"]`); essas pastas são criadas se não existirem e ficam graváveis dentro do sandbox, em qualquer nível. Se o campo for omitido, um perfil embutido usa a lista padrão (o `agy` usa `.gemini` e `.config/antigravity`); uma lista explícita, mesmo vazia, substitui o padrão. Caminhos relativos são tirados da sua pasta pessoal. `~/.ssh` e o diretório de configuração do aish continuam ocultos, mesmo se forem listados. Se uma camada não estiver disponível (por exemplo, sem `bwrap`) ou o nível for `off`, a aba mostra um aviso.
- **Caminho da chave:** o campo opcional de chave privada guarda apenas o caminho em `servers.json`; a chave é lida em memória ao conectar e nunca é copiada nem salva pelo aish.
- **ssh-agent:** as chaves do agent são usadas só para assinar; o material privado não entra no aish.
- **Limites:** a host key aceita na primeira conexão passa a ser confiável; para hosts sensíveis, confira a impressão digital por outro canal.
