# Security

[Português](pt-BR/seguranca.md)

- **No remote footprint:** only standard SSH and SFTP; nothing is installed on servers.
- **Secrets:** passwords live only in the OS vault (Win32 Credential Manager / Secret Service). `servers.json` stores metadata and opaque references. "System keys" stores no secret; private keys are read from `~/.ssh` in memory and never copied.
- **Host keys:** trust on first use with `known_hosts`; a changed key requires explicit replacement. Applies to every authentication method.
- **Read mode by default:** SFTP writes are blocked; only a diagnostic allowlist runs without confirmation; anything else needs one-click approval. Edit mode must be enabled per tab.
- **MCP bridge:** listens on `127.0.0.1` on an ephemeral port with a random Bearer token, per invocation; the per-tab workspace is deleted when the tab closes.
- **Key file path:** the optional private key field stores only the path in `servers.json`; the key is read into memory when connecting and never copied or saved by aish.
- **ssh-agent:** keys in the agent are used for signing only; the private material never enters aish.
- **Limits:** a host key you accept on first use is trusted; verify the fingerprint out of band for sensitive hosts.
