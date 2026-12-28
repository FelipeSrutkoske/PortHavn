# PortHavn

CLI e TUI em Go com **Charmbracelet** (`bubbletea` + `lipgloss`) para descobrir, inspecionar e liberar portas ocupadas sem perder tempo caçando PID no terminal.

## Instalar e atualizar

Com Go 1.27 ou superior e Make, execute na raiz do projeto

```sh
make install
porthavn --version
porthavn free 3000
porthavn update --check
porthavn update
```

O alvo instala em `~/.local/bin`. Inclua a pasta no `PATH` ou escolha outro destino com `make install INSTALL_DIR="$HOME/bin"`. Também é possível usar `go install github.com/FelipeSrutkoske/PortHavn/cmd/porthavn@latest` em uma versão publicada com o módulo oficial.

`porthavn update` e `porthavn upgrade` mostram a versão encontrada e pedem confirmação antes da troca. A consulta com `--check` preserva o executável. Use `-y` para confirmar automaticamente, `--force` para reinstalar e `--version v0.2.0` para escolher uma release existente.

Quando há uma release, o PortHavn baixa o pacote do sistema e da arquitetura atuais, confere o SHA-256 com `checksums.txt` e só então substitui o executável. Se o GitHub informar que ainda não há release no repositório oficial, a CLI consulta o módulo Go e compila a versão encontrada em uma pasta temporária. Essa alternativa exige Go no `PATH`. Falhas de rede, versões explícitas e forks (`--repo` ou `PORTHAVN_REPO`) não acionam a alternativa.

### Instalação por release

Quando houver uma release para Linux ou macOS, o script `install.sh` também instala o pacote com verificação de SHA-256. Exige `curl`, `tar` e `sha256sum` ou `shasum`.

```sh
sh install.sh
# Para escolher uma release já publicada
VERSION=v0.2.0 INSTALL_DIR="$HOME/bin" sh install.sh
```

## Publicando uma nova release

O projeto já inclui `.goreleaser.yml` e `.github/workflows/release.yml`. Ao criar e enviar uma tag `v*`, o GitHub Actions compila binários estáticos para `linux`/`darwin` (`amd64`/`arm64`), gera `checksums.txt` e publica na aba **Releases**:

```bash
git tag v0.1.0
git push origin v0.1.0
```

## Uso rápido

### Modo TUI (interativo)

```bash
porthavn
```

Ou já focado em uma porta/categoria:

```bash
porthavn watch 3000
porthavn watch --dev
porthavn watch --docker
porthavn watch --infra --interval 1s
```

### Modo CLI (direto no terminal / scripts)

```bash
porthavn 3000                        # atalho para `who 3000`
porthavn who 3000                    # mostra resumo da porta
porthavn inspect 3000                # exibe detalhes completos (acesso, container, árvore, binário, cmd)
porthavn ls                          # lista todas as portas em escuta
porthavn ls --dev --tcp              # filtros de categoria e protocolo combináveis
porthavn ls --docker                 # apenas containers Docker/Podman
porthavn ls --sort mem --desc --user # ordena por memória descendente, ocultando protegidas sem PID
porthavn ls --tcp --json             # saída em JSON para scripts
porthavn kill 3000                   # SIGTERM com confirmação (ou docker stop)
porthavn kill 3000 -9 -y             # SIGKILL sem confirmação
porthavn kill 3000 --dry-run         # prévia dos alvos e dependências sem emitir sinais
porthavn kill 3000 --tree -y         # encerra o processo e descendentes detectados (requer /proc no Linux)
porthavn diff save                   # salva referência local de portas do projeto atual
porthavn diff                        # compara portas atuais (novas, ausentes e local -> todas as interfaces)
porthavn diff show                   # exibe a referência local salva
porthavn diff delete                 # remove a referência local salva
porthavn free 3000 -n 5              # próximas 5 portas TCP livres
porthavn wait 5432 --until open --timeout 30s
porthavn wait 3000 --until free --timeout 15s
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
| `f` | Fixar / desafixar porta na watchlist (`~/.config/porthavn/config.json`) |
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
