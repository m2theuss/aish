# Segurança

[English](../security.md)

- **Sem footprint remoto:** apenas SSH e SFTP padrão; nada é instalado nos servidores.
- **Segredos:** senhas ficam somente no cofre do SO (Win32 Credential Manager / Secret Service). `servers.json` guarda metadados e referências opacas. "Chaves do sistema" não guarda segredo; chaves privadas são lidas de `~/.ssh` em memória e nunca copiadas.
- **Host keys:** confiança na primeira conexão com `known_hosts`; uma chave alterada exige substituição explícita. Vale para todos os métodos de autenticação.
- **Modo leitura por padrão:** escritas SFTP bloqueadas; só a allowlist diagnóstica roda sem confirmação; o restante exige aprovação com um clique. O Modo edição é ativado por aba.
- **Ponte MCP:** escuta em `127.0.0.1`, porta efêmera, com token Bearer aleatório por invocação; o workspace da aba é apagado ao fechá-la.
- **Caminho da chave:** o campo opcional de chave privada guarda apenas o caminho em `servers.json`; a chave é lida em memória ao conectar e nunca é copiada nem salva pelo aish.
- **ssh-agent:** as chaves do agent são usadas só para assinar; o material privado não entra no aish.
- **Limites:** a host key aceita na primeira conexão passa a ser confiável; para hosts sensíveis, confira a impressão digital por outro canal.
