# Security

[Português](pt-BR/seguranca.md)

- **No remote footprint:** only standard SSH and SFTP; nothing is installed on servers.
- **Secrets:** passwords live only in the OS vault (Win32 Credential Manager / Secret Service). `servers.json` stores metadata and opaque references. "System keys" stores no secret; private keys are read from `~/.ssh` in memory and never copied.
- **Host keys:** trust on first use with `known_hosts`; a changed key requires explicit replacement. Applies to every authentication method.
- **Read mode by default:** SFTP writes are blocked; only a diagnostic allowlist runs without confirmation; anything else needs one-click approval. Edit mode must be enabled per tab.
- **MCP bridge:** listens on `127.0.0.1` on a random port and requires a random Bearer token created for each invocation. The per-tab temporary workspace is deleted when the tab closes.
- **Prompt Shield:** output from the server (`sftp_read`, `sftp_tail` and `ssh_exec` results) is wrapped in a block with a random delimiter and a notice telling the agent to treat it as untrusted data. This lowers the risk of prompt injection through remote content but does not remove it.
- **Agent sandbox:** the `sandbox` field of each profile in `agents.json` accepts `strict` (default), `standard` or `off`. On Linux, with `bwrap` (bubblewrap) installed, the filesystem is read-only, writes are allowed only in the tab workspace and `/tmp`, and `~/.ssh` and the aish config directory are hidden. `strict` also isolates the PID and IPC namespaces. On Windows the agent runs in a Job Object that ends its processes with the session, plus a restricted low-integrity token when available. A profile can also list `writable_dirs` in `agents.json` (for example `[".config/myagent"]`); those directories are created if missing and become writable inside the sandbox, at any level. When the field is omitted, a built-in profile uses its default list (`agy` defaults to `.gemini` and `.config/antigravity`); an explicit list, even an empty one, replaces the default. Relative paths are taken from your home directory. `~/.ssh` and the aish config directory stay hidden even if listed. If a layer is unavailable (for example `bwrap` is missing), or the level is `off`, the tab shows a warning.
- **Key file path:** the optional private key field stores only the path in `servers.json`; the key is read into memory when connecting and never copied or saved by aish.
- **ssh-agent:** keys in the agent are used for signing only; the private material never enters aish.
- **Limits:** a host key you accept on first use is trusted; verify the fingerprint out of band for sensitive hosts.
