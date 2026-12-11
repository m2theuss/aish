# Design

## Context

Evidência levantada no código e no ambiente (ver proposal.md para a motivação):

- **Presets atuais estão corretos.** `DefaultProfileRegistry()` declara `EmptyPromptArgs: strSlicePtr()` para `agy` (`profiles.go:246`) e `["--skip-trust"]` para `gemini` (`profiles.go:298`). `Resolve` com prompt vazio usa esse valor e resulta em zero args para o `agy`.
- **Causa real: `agents.json` legado.** O arquivo em `%APPDATA%\aish\agents.json` (gerado em 07/12, antes de `empty_prompt_args` existir, introduzido na change arquivada `2026-12-08-agnostic-agent-runtime-decoupling`) não tem `empty_prompt_args`, `mcp_mode` nem `writable_dirs` em nenhum perfil. Nesse caso `Resolve` (`profiles.go:743-751`) cai em `dropEmptyPromptArgs`, que só remove tokens contendo `{{prompt}}`. O par `-i`/`{{prompt}}` vira `["-i"]`. Antes dessa change arquivada havia um filtro hardcoded de `-i`/`--prompt`; ele foi removido a favor do campo declarativo, mas nenhum caminho completa arquivos antigos.
- **`EnsureProfiles` não migra nem faz merge** (`profiles.go:872-885`): só grava o default se o arquivo não existe; senão devolve `ParseProfilesJSON` tal qual. A spec exige preservar edições do usuário. Já existe precedente para completar campos ausentes em memória: `resolvedWritableDirs` (`profiles.go:818`), que usa o preset de mesmo nome quando `writable_dirs` é omitido.
- **Afetados no arquivo real, com prompt vazio:** `agy` → `["-i"]`, `gemini` → `["--skip-trust","-i"]`, `opencode` → `["--prompt"]`. `claude` e `codex` não são afetados (`{{prompt}}` é posicional e some sozinho).
- **CLI real do agy (v1.5.28, instalado na máquina):**
  - `agy -i` / `agy -c -i` sem valor → `flag needs an argument: -i` + usage (reproduz o sintoma 1).
  - `agy "texto"` (posicional) → `Error: unexpected argument "texto". Prompts are read only from -p/--print, -i/--prompt-interactive, or stdin`.
  - `agy -i "verifica os logs"` e `agy -c -i "x y"` são aceitos e sobem o TUI (sem erro de parse). `-i` é alias de `--prompt-interactive` (string); `-c` é booleano.
- **CLI do gemini:** não está instalado nesta máquina, então a sintaxe não foi executada. A documentação oficial ([CLI reference](https://geminicli.com/docs/cli/cli-reference)) define `-i/--prompt-interactive` como string, `-r/--resume` aceitando `latest` e `--skip-trust` como booleano, o que casa com os `args`/`continue_args` do preset. A mensagem exata de erro de `-i` sem valor não foi confirmada.
- **Caminho de argumentos até o processo é fiel.** `ui/agents.go` → `sandbox.Build` → `ptyx.Spawn` → `windows.ComposeCommandLine` (`third_party/go-pty/cmd_windows.go:61`) preservam cada token, inclusive texto com espaços como um único argumento. Não há nenhum ponto onde o texto possa "ocupar o lugar do `-i`".
- **Sintoma 2 não reproduzido.** Com prompt, o `args` do perfil (legado ou atual) resolve para `["-i","<texto>"]`, que o `agy` real aceita. Não encontrei no código caminho que gere o erro "texto no lugar do `-i`" (esse erro só ocorre com o texto posicional, sem `-i`). Ver Open Questions.

## Goals / Non-Goals

**Goals:**
- `@agy`, `@gemini` e `@opencode` sem prompt abrem o agente interativo mesmo com `agents.json` legado, sem exigir que o usuário edite o arquivo.
- Preservar integralmente qualquer edição do usuário (nada de reescrever o arquivo; perfis customizados continuam mandando).
- Fixar por teste o comportamento com prompt (`-i <texto>`, `-c -i <texto>`) para detectar regressão do sintoma 2.

**Non-Goals:**
- Migrar ou reescrever `agents.json` em disco.
- Voltar a hardcodar `-i`/`--prompt` no núcleo (decisão da change arquivada de desacoplamento).
- Alterar os presets (já corretos) ou o fluxo de continuação.
- Corrigir a continuação sem prompt (ver Open Questions).

## Decisions

**D1. Completar `empty_prompt_args` do preset em memória, no `Resolve`, condicionado a args inalterados.**
Novo helper no estilo de `resolvedWritableDirs`: se o perfil não declara `empty_prompt_args` nem `continue_empty_prompt_args`, existe preset embutido de mesmo nome e `Args` e `ContinueArgs` do perfil são iguais aos do preset, usa-se o `EmptyPromptArgs` do preset. A igualdade de `args` garante que o valor herdado combina com o que o usuário realmente executa; se o usuário editou os args, o `empty_prompt_args` do preset poderia estar errado, então nada é herdado.
Alternativas:
- *Reescrever o arquivo na carga (migração):* rejeitada. Viola "preservar integralmente as edições do usuário" e muda o arquivo sem consentimento.
- *Herdar sempre pelo nome, sem comparar args:* rejeitada. Aplicaria `[]` a um `agy` com `args` editados e poderia descartar flags que o usuário quer manter.
- *Heurística genérica (descartar o flag `-x` imediatamente anterior ao `{{prompt}}`):* rejeitada. Dá falso positivo com flag booleano seguido de prompt posicional (`--verbose {{prompt}}`) e reintroduz conhecimento implícito de flags no núcleo.
- *Hardcode de `-i`/`--prompt` como antes:* rejeitada. Contraria a change `agnostic-agent-runtime-decoupling`.

**D2. Onde aplicar: dentro de `Resolve`, não em `Get`/`GetOrFallback`.**
`Get` alimenta `Validate`, a UI e a edição de perfis; modificar o perfil ali faria o preset "aparecer" declarado e poderia vazar para um `SaveProfiles`. Em `Resolve` o efeito fica restrito à montagem de argumentos e nunca é persistido.

**D3. Teste de regressão usa o JSON legado real.**
Os perfis `agy`, `gemini`, `opencode` do arquivo legado são embutidos como fixture e passados por `ParseProfilesJSON` + `Resolve`, cobrindo: sem prompt (primeira e continuação), com prompt, `args` editados, `empty_prompt_args` explícito, e perfil de nome desconhecido. Isso também prova o requisito "arquivo não reescrito" (nenhuma chamada a `SaveProfiles`).

## Risks / Trade-offs

- [Deriva entre preset e arquivo legado: o preset muda no futuro e o legado herda o novo valor] → Aceitável e desejado: a herança só vale enquanto `args`/`continue_args` forem idênticos ao preset atual; se o preset mudar seus `args`, a igualdade deixa de valer e o comportamento volta ao de `dropEmptyPromptArgs`. Mitigação: o teste usa os `args` do preset corrente como referência, de modo que uma mudança futura nos presets precise atualizar a fixture legada conscientemente.
- [Herança some silenciosamente quando o usuário edita qualquer arg] → Documentar na nota de docs que perfis editados devem declarar `empty_prompt_args`.
- [Preset `gemini` não foi validado contra o binário real] → Risco baixo: só reaproveita o `empty_prompt_args` já existente no preset e a documentação oficial confirma a sintaxe. Registrar no teste manual da change que a verificação com o binário real fica pendente.

## Open Questions

- **Sintoma 2 ("com `@agy <texto>` o texto entra no lugar do `-i`").** Não reproduzido: o código resolve para `["-i","<texto>"]`, o `agy` real aceita e a cadeia de spawn preserva os tokens. Se o erro persistir depois do fix, preciso do texto exato da mensagem, da versão do `aish` em uso (o `aish.exe` do repositório é de 09/12) e se há wrapper/alias em volta do `agy`. Não bloqueia esta change; os testes novos fixam o comportamento com prompt.
- **Continuação sem prompt perde o flag de retomada.** `Resolve` usa `ContinueEmptyPromptArgs` quando existe e, senão, `EmptyPromptArgs`. Nenhum preset define `continue_empty_prompt_args`, então o segundo `@agy` (sem texto) na mesma aba sobe uma sessão nova em vez de `agy -c`; o mesmo vale para `@gemini` (`-r latest`), `@claude` (`-c`), `@codex` (`resume --last`) e `@opencode` (`--continue`). É um defeito da mesma área, mas muda o comportamento de todos os presets e é independente de `agents.json` legado; fica fora do escopo e proposto como change própria.
