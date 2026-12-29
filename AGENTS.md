# AGENTS.md — rules for whoever changes this code

Firewall appliance for Debian 13: Go (Cobra, Echo v5) with an embedded Vue 3 SPA (Vite+, Tailwind 4) over nftables.
The specification is in `openspec/`; read the change's `design.md`, also of those in `openspec/changes/archive/`, before a structural change.

## Never

- Never test against a production firewall. Use the network namespaces (`make test-integration`) or the lab.
- Never commit Sophos material (ISO, manual, images, backups), nor real addresses, names or screenshots of a real
  firewall. Behaviour comes from the public manual; code, texts and images are our own.
- Never put a secret in a process argument, a log line, the changelog or an API response.
- Never let the web process run a command or write a system file: it sends a typed configuration to the agent.

## Always

- English for code, comments, messages, commits, specs and docs; other languages only in the catalogs (`frontend/src/pt-BR.js`, `frontend/src/es.js`, `site/*.json`, `docs/diagrams/pt-BR.json`) and in `docs/pt-BR/`, whose guides follow the English ones.
- Behaviour change → OpenSpec change with testable scenarios.
- A new API route updates the OpenAPI document in the same commit.
- Protection rules live in the server and the agent, never only in the UI.
