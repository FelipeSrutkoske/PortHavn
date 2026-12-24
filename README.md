# Gatewatch

CLI e TUI em Go com **Charmbracelet** (`bubbletea` + `lipgloss`) para descobrir, inspecionar e liberar portas ocupadas sem perder tempo caçando PID no terminal.

## Instalação

### Via script (Linux / macOS — padrão open-source)

```bash
curl -fsSL https://raw.githubusercontent.com/FelipeSrutkoske/Havn/main/install.sh | sh
```

Opções via variáveis de ambiente:

```bash
INSTALL_DIR=/usr/local/bin VERSION=v0.1.0 curl -fsSL https://raw.githubusercontent.com/FelipeSrutkoske/Havn/main/install.sh | sh
```

### Via `make install` (build local)

```bash
make install   # instala em ~/.local/bin/gatewatch
```

### Via `go install`

```bash
go install github.com/FelipeSrutkoske/Havn/cmd/gatewatch@latest
```

## Atualização (`gatewatch update`)

```bash
gatewatch update           # verifica e atualiza para a última release do GitHub (com SHA-256)
gatewatch update --check   # apenas verifica se há nova versão
gatewatch update -y        # atualiza sem pedir confirmação
gatewatch update --version v0.2.0
```

> Para apontar para outro fork/repositório: use `--repo owner/repo` ou `GATEWATCH_REPO=owner/repo`.

## Publicando uma nova release

O projeto já inclui `.goreleaser.yml` e `.github/workflows/release.yml`. Ao criar e enviar uma tag `v*`, o GitHub Actions compila binários estáticos para `linux`/`darwin` (`amd64`/`arm64`), gera `checksums.txt` e publica na aba **Releases**:

```bash
git tag v0.1.0
git push origin v0.1.0
```

## Uso rápido

### Modo TUI (interativo)

```bash
gatewatch
```

Ou já focado em uma porta/categoria:

```bash
gatewatch watch 3000
gatewatch watch --dev
gatewatch watch --docker
```

### Modo CLI (direto no terminal / scripts)

```bash
gatewatch 3000                  # atalho para `who 3000`
gatewatch who 3000              # mostra processo, dir, cmd, memória, uptime e Docker
gatewatch ls                    # lista todas as portas em escuta
gatewatch ls --dev              # apenas portas/processos de desenvolvimento
gatewatch ls --docker           # apenas containers Docker
gatewatch ls --tcp --json       # saída em JSON para scripts
gatewatch kill 3000             # SIGTERM com confirmação (ou docker stop)
gatewatch kill 3000 -9 -y       # SIGKILL sem confirmação
gatewatch kill 3000 --tree -y   # encerra o processo e os filhos
gatewatch free 3000 -n 5        # próximas 5 portas TCP livres
gatewatch wait 5432 --until open --timeout 30s
gatewatch wait 3000 --until free --timeout 15s
```

## Atalhos da TUI

| Tecla | Ação |
|---|---|
| `j` / `k` / `↑` / `↓` | Navegar pela lista |
| `tab` / `shift+tab` / `1`-`7` | Alternar filtros (`Todos`, `Dev`, `Docker`, `Fixadas`, `TCP`, `UDP`, `Sistema`) |
| `/` | Buscar por porta, PID, nome, diretório, comando ou container |
| `enter` | Abrir painel de detalhes (em terminais estreitos; em largos fica lado a lado) |
| `x` / `delete` | Parar processo (`SIGTERM`) ou container (`docker stop`) com confirmação |
| `X` / `K` | Forçar encerramento (`SIGKILL` / `docker kill`) |
| `f` | Fixar / desafixar porta na watchlist (`~/.config/gatewatch/config.json`) |
| `c` / `C` / `Y` | Copiar URL / comando / PID (`wl-copy`, `xclip`, `xsel` ou `OSC52`) |
| `n` | Encontrar próximas portas livres |
| `s` / `S` | Trocar campo / inverter ordenação |
| `p` / `espaço` | Pausar ou retomar atualização automática (2s) |
| `r` | Atualizar imediatamente |
| `?` | Abrir ajuda de atalhos |
| `q` / `ctrl+c` | Sair |

## Recursos incluídos

- **Scanner `ss` com fallback para `lsof`** (TCP + UDP, IPv4 e IPv6).
- **Enriquecimento via `/proc/<pid>`**: `cwd`, `cmdline`, usuário, memória RSS, uptime, `PPID` e filhos.
- **Detecção automática de Docker / Compose**: identifica o container dono da porta e oferece `docker stop` em vez de matar `docker-proxy`.
- **Kill seguro**: confirmação inline, aviso para processos críticos do sistema, opção de matar árvore de processos e verificação pós-kill se a porta realmente foi liberada.
- **Watchlist de portas fixadas**: mostra rapidamente quais portas favoritas estão livres.
- **Live refresh** com destaque discreto (`+`) para portas recém-abertas.
- **Saída `--json`** nos comandos `ls`, `who`, `inspect`, `kill` e `free`.

## Testes

```bash
go test -race ./...
go vet ./...
```

## Licença

Distribuído sob a **PolyForm Noncommercial License 1.0.0** — você pode usar, estudar, modificar e compartilhar para fins **não comerciais** (uso pessoal, estudo, projetos hobby, educação), mas **não** pode vender, comercializar ou embutir em produto/serviço pago sem autorização prévia. Veja [LICENSE](LICENSE).
