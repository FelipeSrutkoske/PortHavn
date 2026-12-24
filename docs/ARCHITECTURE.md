# Gatewatch — Design & Architecture

Gatewatch é uma CLI + TUI feita em Go com **Charmbracelet** (`bubbletea` + `lipgloss`) e `cobra` para resolver o fluxo diário de **"porta ocupada, parando serviço"**: descobrir rapidamente o que está usando uma porta, inspecionar contexto real do processo/container, liberar a porta com segurança e monitorar portas em tempo real.

## Princípios

1. **Resposta imediata**: abrir `gatewatch` mostra todas as portas em escuta com contexto real; `gatewatch who 3000` ou `gatewatch 3000` responde em uma linha clara; `gatewatch kill 3000` libera a porta com segurança.
2. **Contexto antes de matar**: além do nome do processo e PID, exibe `cwd`, comando completo, usuário, memória RSS, uptime, `PPID`/filhos e container Docker associado.
3. **Ação segura**: `SIGTERM` por padrão, confirmação antes de encerrar, aviso para processos do sistema (`PID 1`, portas `< 1024`, `sshd`, `systemd`), `docker stop` quando a porta é publicada por container, e verificação se a porta realmente liberou após o sinal.
4. **TUI limpa e sóbria**: sem excesso visual, hierarquia por tipografia, alinhamento e cor funcional discreta; layout responsivo (painel de inspeção lateral em terminais largos, inferior/overlay em terminais estreitos).

## Funcionalidades incluídas no mesmo escopo

| Recurso | Por que pertence ao escopo |
|---|---|
| Scanner `ss` + fallback `lsof` | Lista todas as portas TCP/UDP em escuta no Linux sem exigir root (usa `-p` quando disponível). |
| Enriquecimento `/proc/<pid>` | Mostra projeto (`cwd`), `cmdline`, usuário, memória RSS, uptime, `PPID` e processos filhos. |
| Integração Docker (opcional) | Identifica containers publicando a porta via `docker ps` e oferece `docker stop` em vez de matar `docker-proxy`. |
| Filtros & categorias | `Todos`, `Dev`, `Docker`, `TCP`, `UDP`, `Sistema` + busca instantânea `/` e ordenação (`s`). |
| Kill em 2 níveis + árvore | `SIGTERM` (`k`), `SIGKILL` (`K`), matar árvore de processos (`npm` -> `node`/`vite`), verificação pós-kill. |
| Watchlist / Favoritos | Fixar portas frequentes (`3000`, `5432`, `6379`) em `~/.config/gatewatch/config.json` para checar status `OPEN`/`FREE`. |
| Próxima porta livre | `gatewatch free [start]` e atalho `n` na TUI para achar rapidamente uma porta disponível. |
| Wait de porta | `gatewatch wait <port> --until free\|open` para scripts e automação de dev. |
| Copiar rápido | Copiar URL (`http://localhost:<port>`), PID ou comando via `wl-copy`/`xclip`/`OSC52`. |
| Live refresh | Atualização automática a cada 2s (pausável com `p`), destacando portas recém-abertas. |

## Arquitetura

- `cmd/gatewatch`: entrypoint fino.
- `internal/model`: structs de domínio (`PortEntry`, `ProcessInfo`, `ContainerInfo`, `Filter`, `SortMode`, `KillResult`).
- `internal/ports`: `Scanner` (`ss` + fallback `lsof`), enriquecimento `/proc`, detecção Docker, tabela de serviços conhecidos e `Killer` seguro.
- `internal/config`: persistência leve de portas favoritas.
- `internal/tui`: modelo Elm-architecture em Bubble Tea, views em Lip Gloss e suporte a clipboard.
- `internal/cli`: subcomandos Cobra (`ls`, `who`, `kill`, `free`, `wait`, `inspect`, `watch`) e saída `--json`.

## Trade-offs considerados

- **Go + Charmbracelet vs Rust/Node**: Go gera binário único com startup instantâneo e ecossistema Charmbracelet nativo (`bubbletea` + `lipgloss`).
- **Parsing de `ss` + `/proc` vs eBPF/netlink puro**: `ss -H -tulpn` + `/proc/<pid>` é leve, portátil, legível, sem exigir `CAP_NET_ADMIN` e trivial de testar com fixtures. Fallback para `lsof` cobre ambientes onde `ss` não está disponível.
- **Docker CLI vs socket HTTP**: chamar `docker ps --format` evita puxar SDK pesada do Docker e falha silenciosamente quando o Docker não está instalado ou acessível.
