# Havn

CLI e TUI em Go com **Charmbracelet** (`bubbletea` + `lipgloss`) para descobrir, inspecionar e liberar portas ocupadas sem perder tempo caçando PID no terminal.

## Instalação

### Via script (Linux / macOS — padrão open-source)

```bash
curl -fsSL https://raw.githubusercontent.com/FelipeSrutkoske/Havn/main/install.sh | sh
```

Opções via variáveis de ambiente (passadas para o `sh` após o pipe):

```bash
curl -fsSL https://raw.githubusercontent.com/FelipeSrutkoske/Havn/main/install.sh | INSTALL_DIR=/usr/local/bin VERSION=v0.1.0 sh
```

### Via `make install` (build local)

```bash
make install   # instala em ~/.local/bin/havn
```

### Via `go install`

```bash
go install github.com/FelipeSrutkoske/Havn/cmd/havn@latest
```

## Atualização (`havn update`)

```bash
havn update           # verifica e atualiza para a última release do GitHub (com SHA-256)
havn update --check   # apenas verifica se há nova versão
havn update -y        # atualiza sem pedir confirmação
havn update --version v0.2.0
```

> Para apontar para outro fork/repositório: use `--repo owner/repo` ou `HAVN_REPO=owner/repo`.

## Publicando uma nova release

O projeto já inclui `.goreleaser.yml` e `.github/workflows/release.yml`. Ao criar e enviar uma tag `v*`, o GitHub Actions compila binários estáticos para `linux`/`darwin` (`amd64`/`arm64`), gera `checksums.txt` e publica na aba **Releases**:

```bash
git tag v0.1.0
git push origin v0.1.0
```

## Uso rápido

### Modo TUI (interativo)

```bash
havn
```

Ou já focado em uma porta/categoria:

```bash
havn watch 3000
havn watch --dev
havn watch --docker
havn watch --infra --interval 1s
```

### Modo CLI (direto no terminal / scripts)

```bash
havn 3000                        # atalho para `who 3000`
havn who 3000                    # mostra resumo da porta
havn inspect 3000                # exibe detalhes completos (acesso, container, árvore, binário, cmd)
havn ls                          # lista todas as portas em escuta
havn ls --dev --tcp              # filtros de categoria e protocolo combináveis
havn ls --docker                 # apenas containers Docker/Podman
havn ls --sort mem --desc --user # ordena por memória descendente, ocultando protegidas sem PID
havn ls --tcp --json             # saída em JSON para scripts
havn kill 3000                   # SIGTERM com confirmação (ou docker stop)
havn kill 3000 -9 -y             # SIGKILL sem confirmação
havn kill 3000 --dry-run         # prévia dos alvos e dependências sem emitir sinais
havn kill 3000 --tree -y         # encerra o processo e descendentes detectados (requer /proc no Linux)
havn diff save                   # salva referência local de portas do projeto atual
havn diff                        # compara portas atuais (novas, ausentes e local -> todas as interfaces)
havn diff show                   # exibe a referência local salva
havn diff delete                 # remove a referência local salva
havn free 3000 -n 5              # próximas 5 portas TCP livres
havn wait 5432 --until open --timeout 30s
havn wait 3000 --until free --timeout 15s
```

## Atalhos da TUI

| Tecla | Ação |
|---|---|
| `j` / `k` / `↑` / `↓` | Navegar pela lista |
| `g` / `G` / `pgup` / `pgdn` | Início, fim e página |
| `ctrl+d` / `ctrl+u` | Meia página abaixo / acima |
| `tab` / `shift+tab` / `1`-`8` | Alternar filtros (`Todos`, `Dev`, `Docker`, `Infra`, `Fixadas`, `TCP`, `UDP`, `Sistema`) |
| `/` | Buscar por porta, PID, serviço, projeto, alcance ou container (`ctrl+w`/`ctrl+u`/`↑`/`↓`) |
| `u` | Ocultar / mostrar portas protegidas sem PID |
| `enter` / `i` | Abrir detalhes completos (com rolagem) |
| `b` | Comparar portas com a referência local salva (`s` salvar, `d` remover) |
| `x` / `delete` | Parar processo (`SIGTERM`) ou container (`docker stop`) com confirmação |
| `X` / `K` | Forçar encerramento (`SIGKILL` / `docker kill`) |
| `f` | Fixar / desafixar porta na watchlist (`~/.config/havn/config.json`) |
| `c` / `C` / `Y` | Copiar URL / comando / PID (`pbcopy`, `wl-copy`, `xclip`, `xsel` ou `OSC52`) |
| `n` | Encontrar próximas portas livres (navegar, copiar, fixar ou ajustar faixa) |
| `s` / `S` | Trocar campo / inverter ordenação |
| `p` / `espaço` | Pausar ou retomar atualização automática |
| `r` | Atualizar imediatamente |
| `?` | Abrir ajuda de atalhos |
| `q` / `ctrl+c` | Sair |

## Recursos incluídos

- **Scanner `ss` com fallback para `lsof`** (TCP + UDP, IPv4 e IPv6).
- **Enriquecimento via `/proc/<pid>`**: `cwd`, `exe`, `cmdline`, usuário, memória RSS, uptime, `PPID` e filhos.
- **Detecção automática de Docker / Podman / Compose**: identifica o container dono da porta e oferece `stop`/`kill` em vez de matar `docker-proxy`.
- **Kill seguro**: confirmação inline, aviso para processos críticos do sistema, revalidação do alvo antes de agir, opção de matar árvore de processos (via `/proc` em todas as threads no Linux; em plataformas sem `/proc`, como macOS, exibe aviso e atua apenas no processo principal) e verificação pós-kill da ocupação da porta (TCP e UDP).
- **Watchlist de portas fixadas**: mostra rapidamente quais portas favoritas estão livres.
- **Live refresh** com destaque discreto (`+`) para portas recém-abertas.
- **Saída `--json`** nos comandos `ls`, `who`, `inspect`, `kill` (incluindo `--dry-run`), `diff` e `free`.

## Testes

```bash
go test -race ./...
go vet ./...
```

## Licença

Distribuído sob a **PolyForm Noncommercial License 1.0.0** — você pode usar, estudar, modificar e compartilhar para fins **não comerciais** (uso pessoal, estudo, projetos hobby, educação), mas **não** pode vender, comercializar ou embutir em produto/serviço pago sem autorização prévia. Veja [LICENSE](LICENSE).
