# PortHavn — Design & Architecture

PortHavn é uma CLI + TUI feita em Go com **Charmbracelet** (`bubbletea` + `lipgloss`) e `cobra` para resolver o fluxo diário de **"porta ocupada, parando serviço"**: descobrir rapidamente o que está usando uma porta, inspecionar contexto real do processo/container, liberar a porta com segurança e monitorar portas em tempo real.

## Princípios

1. **Resposta imediata**: abrir `porthavn` mostra todas as portas em escuta com contexto real; `porthavn who 3000` ou `porthavn 3000` responde em uma linha clara; `porthavn kill 3000` libera a porta com segurança.
2. **Contexto antes de matar**: além do nome do processo e PID, exibe `cwd`, binário, comando completo, usuário, memória RSS, uptime, `PPID`/filhos e container Docker/Podman associado.
3. **Ação segura**: `SIGTERM` por padrão, confirmação antes de encerrar, aviso para processos do sistema (`PID 1`, portas `< 1024`, `sshd`, `systemd`), `docker stop`/`podman stop` quando a porta é publicada por container, e verificação se a porta realmente liberou após o sinal.
4. **TUI limpa e sóbria**: sem excesso visual, hierarquia por tipografia, alinhamento e cor funcional discreta; paleta adaptativa Harbor/Slate para terminais claros e escuros; layout responsivo (painel de inspeção lateral em terminais largos, modal rolável em terminais estreitos).

## Funcionalidades incluídas no mesmo escopo

| Recurso | Por que pertence ao escopo |
|---|---|
| Scanner `ss` + fallback `lsof` | Lista todas as portas TCP/UDP em escuta no Linux sem exigir root (usa `-p` quando disponível). |
| Enriquecimento `/proc/<pid>` | Mostra projeto (`cwd`), binário (`exe`), `cmdline`, usuário, memória RSS, uptime, `PPID` e processos filhos. |
| Integração Docker/Podman (opcional) | Identifica containers publicando a porta via `docker ps` / `podman ps` e oferece `stop`/`kill` em vez de matar `docker-proxy`. |
| Filtros & categorias | `Todos`, `Dev`, `Docker`, `Infra`, `Fixadas`, `TCP`, `UDP`, `Sistema` + busca instantânea `/` e ordenação (`s`/`S`). |
| Kill em 2 níveis + árvore | `SIGTERM` (`x`), `SIGKILL` (`X`/`K`), prévia `--dry-run`, matar árvore de processos (`npm` -> `node`/`vite`), verificação pós-kill. |
| Baseline diff | `porthavn diff save`/`show`/`delete` e modal `b` na TUI para detectar portas novas, ausentes e ampliação de exposição. |
| Auto-atualização | `porthavn update` consulta releases do GitHub com verificação SHA-256. |
| Watchlist / Favoritos | Fixar portas frequentes (`3000`, `5432`, `6379`) em `~/.config/porthavn/config.json` para checar status `OPEN`/`FREE`. |
| Próxima porta livre | `porthavn free [start]` e atalho `n` na TUI para achar rapidamente uma porta disponível. |
| Wait de porta | `porthavn wait <port> --until free\|open` para scripts e automação de dev. |
| Copiar rápido | Copiar URL contextual, PID ou comando via `pbcopy`/`wl-copy`/`xclip`/`xsel`/`OSC52`. |
| Live refresh | Atualização automática a cada 2s (configurável via `--interval`, pausável com `p`), destacando portas recém-abertas. |

## Arquitetura

- `cmd/porthavn`: entrypoint fino.
- `internal/model`: structs de domínio (`PortEntry`, `ProcessInfo`, `ContainerInfo`, `Category`, `SortMode`, `KillResult`).
- `internal/ports`: `Scanner` (`ss` + fallback `lsof`), enriquecimento `/proc`, detecção Docker/Podman, baselines de diff, tabela de serviços conhecidos e `Killer` seguro.
- `internal/config`: persistência atômica de portas favoritas.
- `internal/updater`: consulta e instalação de releases do GitHub com verificação SHA-256.
- `internal/tui`: modelo Elm-architecture em Bubble Tea, views em Lip Gloss com paleta adaptativa Harbor/Slate e suporte a clipboard.
- `internal/cli`: subcomandos Cobra (`ls`, `who`, `inspect`, `kill`, `diff`, `free`, `wait`, `watch`, `update`) e saída `--json`.

## Trade-offs considerados

- **Go + Charmbracelet vs Rust/Node**: Go gera binário único com startup instantâneo e ecossistema Charmbracelet nativo (`bubbletea` + `lipgloss`).
- **Parsing de `ss` + `/proc` vs eBPF/netlink puro**: `ss -H -tulpn` + `/proc/<pid>` é leve, portátil, legível, sem exigir `CAP_NET_ADMIN` e trivial de testar com fixtures. Fallback para `lsof` cobre ambientes onde `ss` não está disponível.
- **Docker/Podman CLI vs socket HTTP**: chamar `docker ps --format` / `podman ps --format` evita puxar SDK pesada e falha silenciosamente quando o runtime não está instalado ou acessível.
