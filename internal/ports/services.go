package ports

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

type serviceMeta struct {
	Name        string
	Description string
	Category    model.Category
}

var knownServices = map[int]serviceMeta{
	21:    {"FTP", "transferência de arquivos", model.CatSystem},
	22:    {"SSH", "acesso remoto seguro ao terminal", model.CatSystem},
	25:    {"SMTP", "envio de e-mail", model.CatSystem},
	53:    {"DNS", "resolução de nomes de domínio", model.CatSystem},
	67:    {"DHCP", "servidor de endereços IP na rede", model.CatSystem},
	68:    {"DHCP", "cliente de rede automática", model.CatSystem},
	80:    {"HTTP", "servidor web", model.CatSystem},
	110:   {"POP3", "recebimento de e-mail", model.CatSystem},
	123:   {"NTP", "sincronização de relógio do sistema", model.CatSystem},
	143:   {"IMAP", "acesso a caixa de e-mail", model.CatSystem},
	443:   {"HTTPS", "servidor web seguro (TLS)", model.CatSystem},
	445:   {"SMB", "compartilhamento de arquivos na rede", model.CatSystem},
	546:   {"DHCPv6", "cliente de rede IPv6", model.CatSystem},
	631:   {"CUPS", "serviço de impressão do sistema", model.CatSystem},
	1025:  {"Mailpit SMTP", "captura local de e-mails de dev", model.CatDev},
	1080:  {"SOCKS", "proxy local de rede", model.CatInfra},
	1433:  {"MSSQL", "banco SQL Server", model.CatInfra},
	1521:  {"Oracle DB", "banco de dados Oracle", model.CatInfra},
	1900:  {"SSDP/UPnP", "descoberta de dispositivos na LAN", model.CatSystem},
	2019:  {"Caddy Admin", "API de administração do proxy Caddy", model.CatInfra},
	2375:  {"Docker API", "API do Docker sem TLS", model.CatInfra},
	2376:  {"Docker TLS", "API segura do Docker", model.CatInfra},
	3000:  {"Dev Web", "frontend/API local (Node/Next/React)", model.CatDev},
	3001:  {"Dev Web", "frontend/API local alternativa", model.CatDev},
	3002:  {"Dev Web", "frontend/API local", model.CatDev},
	3030:  {"Dev Web", "servidor local de desenvolvimento", model.CatDev},
	3100:  {"Loki / Dev", "logs Grafana Loki ou app local", model.CatInfra},
	3200:  {"Tempo", "tracing Grafana Tempo", model.CatInfra},
	3306:  {"MySQL", "banco relacional MySQL/MariaDB", model.CatInfra},
	3389:  {"RDP", "área de trabalho remota", model.CatSystem},
	4000:  {"Dev API", "API/GraphQL/Phoenix em dev", model.CatDev},
	4040:  {"ngrok UI", "painel de túneis ngrok", model.CatDev},
	4173:  {"Vite Preview", "preview de build Vite", model.CatDev},
	4200:  {"Angular", "servidor dev Angular", model.CatDev},
	4321:  {"Astro", "servidor dev Astro", model.CatDev},
	4566:  {"LocalStack", "emulador AWS local", model.CatInfra},
	5000:  {"Flask / Dev", "API Python/Flask ou dev server", model.CatDev},
	5001:  {"Dev API", "API local de desenvolvimento", model.CatDev},
	5173:  {"Vite", "servidor dev Vite com HMR", model.CatDev},
	5174:  {"Vite", "segunda instância Vite", model.CatDev},
	5353:  {"mDNS", "descoberta de hosts .local (Avahi)", model.CatSystem},
	5432:  {"PostgreSQL", "banco relacional PostgreSQL", model.CatInfra},
	5433:  {"PostgreSQL", "instância secundária PostgreSQL", model.CatInfra},
	5555:  {"Prisma Studio", "visualizador de banco Prisma", model.CatDev},
	5672:  {"RabbitMQ", "fila de mensagens AMQP", model.CatInfra},
	5900:  {"VNC", "acesso remoto gráfico", model.CatSystem},
	6006:  {"Storybook", "catálogo de componentes UI", model.CatDev},
	6333:  {"Qdrant", "banco vetorial Qdrant", model.CatInfra},
	6379:  {"Redis", "cache/fila em memória Redis/Valkey", model.CatInfra},
	6380:  {"Redis", "instância secundária Redis", model.CatInfra},
	6443:  {"K8s API", "API do cluster Kubernetes", model.CatInfra},
	6463:  {"Discord RPC", "integração local do Discord", model.CatSystem},
	7000:  {"Dev / AirPlay", "serviço local ou AirPlay", model.CatDev},
	7700:  {"Meilisearch", "motor de busca local", model.CatInfra},
	8000:  {"HTTP Dev", "API Python/FastAPI/Django ou dev", model.CatDev},
	8001:  {"HTTP Dev", "API local alternativa", model.CatDev},
	8025:  {"Mailpit UI", "painel web de e-mails de dev", model.CatDev},
	8080:  {"HTTP Alt", "servidor web/API/proxy local", model.CatDev},
	8081:  {"HTTP Alt", "servidor web alternativo", model.CatDev},
	8090:  {"PocketBase", "backend/SQLite embutido ou app", model.CatDev},
	8123:  {"ClickHouse", "banco analítico ClickHouse HTTP", model.CatInfra},
	8200:  {"Vault", "gerenciador de segredos HashiCorp", model.CatInfra},
	8384:  {"Syncthing UI", "sincronização de arquivos", model.CatSystem},
	8443:  {"HTTPS Alt", "servidor web seguro alternativo", model.CatDev},
	8765:  {"Dev Server", "servidor local de desenvolvimento", model.CatDev},
	8888:  {"Jupyter", "notebooks Jupyter/Python", model.CatDev},
	9000:  {"MinIO / App", "storage S3 local, PHP-FPM ou app", model.CatInfra},
	9001:  {"MinIO UI", "console web do MinIO", model.CatInfra},
	9090:  {"Prometheus", "coleta de métricas Prometheus", model.CatInfra},
	9092:  {"Kafka", "broker de eventos Apache Kafka", model.CatInfra},
	9200:  {"Elasticsearch", "busca/indexação Elasticsearch", model.CatInfra},
	9222:  {"Chrome Debug", "DevTools Protocol do Chrome/Electron", model.CatDev},
	9229:  {"Node Debug", "inspector/debug do Node.js", model.CatDev},
	11434: {"Ollama", "API local de modelos LLM", model.CatInfra},
	15672: {"RabbitMQ UI", "painel web do RabbitMQ", model.CatInfra},
	22000: {"Syncthing", "tráfego de sincronização Syncthing", model.CatSystem},
	27017: {"MongoDB", "banco NoSQL MongoDB", model.CatInfra},
	41641: {"Tailscale", "túnel WireGuard do Tailscale", model.CatSystem},
	51820: {"WireGuard", "VPN WireGuard", model.CatSystem},
	54321: {"Supabase API", "gateway local do Supabase", model.CatInfra},
	54322: {"Supabase DB", "Postgres local do Supabase", model.CatInfra},
	54323: {"Supabase UI", "Studio web do Supabase", model.CatDev},
}

var devProcessHints = []string{
	"node", "npm", "pnpm", "yarn", "bun", "deno", "vite", "next", "nuxt",
	"python", "uvicorn", "gunicorn", "flask", "django", "fastapi", "celery",
	"go", "air", "dlv", "cargo", "rustc", "java", "gradle", "mvn",
	"ruby", "rails", "puma", "php", "artisan", "dotnet", "elixir", "beam",
	"esbuild", "webpack", "rollup", "turbo", "ts-node", "tsx", "nodemon",
	"astro", "svelte", "remix", "storybook", "prisma", "drizzle",
}

var infraProcessHints = []struct {
	needle string
	name   string
	desc   string
}{
	{"postgres", "PostgreSQL", "banco relacional PostgreSQL"},
	{"redis", "Redis", "cache em memória Redis"},
	{"valkey", "Valkey", "cache em memória Valkey"},
	{"mysqld", "MySQL", "banco relacional MySQL"},
	{"mariadbd", "MariaDB", "banco relacional MariaDB"},
	{"mongod", "MongoDB", "banco NoSQL MongoDB"},
	{"nginx", "Nginx", "proxy reverso / servidor web Nginx"},
	{"caddy", "Caddy", "proxy reverso Caddy"},
	{"traefik", "Traefik", "proxy reverso Traefik"},
	{"ollama", "Ollama", "API local de modelos LLM"},
	{"minio", "MinIO", "storage compatível com S3"},
	{"meilisearch", "Meilisearch", "motor de busca local"},
	{"qdrant", "Qdrant", "banco vetorial Qdrant"},
	{"clickhouse", "ClickHouse", "banco analítico ClickHouse"},
	{"prometheus", "Prometheus", "monitoramento e métricas"},
	{"grafana", "Grafana", "dashboards e observabilidade"},
	{"beam.smp", "RabbitMQ/BEAM", "serviço RabbitMQ ou Erlang/Elixir"},
}

var desktopProcessHints = []struct {
	needle string
	name   string
	desc   string
}{
	{"spotify", "Spotify", "cliente Spotify (Spotify Connect)"},
	{"discord", "Discord", "integração RPC do Discord"},
	{"steam", "Steam", "serviço local do cliente Steam"},
	{"code", "VS Code", "servidor interno do editor VS Code"},
	{"antigravity", "Antigravity", "serviço local do Antigravity"},
	{"cursor", "Cursor", "serviço interno do editor Cursor"},
	{"chrome", "Chrome", "processo/debug do Google Chrome"},
	{"chromium", "Chromium", "processo/debug do Chromium"},
	{"electron", "Electron", "app desktop Electron"},
	{"syncthing", "Syncthing", "sincronização de arquivos local"},
	{"tailscaled", "Tailscale", "VPN mesh Tailscale"},
	{"avahi-daemon", "Avahi mDNS", "descoberta de dispositivos na rede local"},
	{"cupsd", "CUPS", "serviço de impressão do Linux"},
	{"systemd-resolve", "systemd-resolved", "resolvedor DNS local do Linux"},
	{"dnsmasq", "dnsmasq", "DNS/DHCP local"},
	{"sshd", "SSH", "servidor SSH para acesso remoto"},
}

var criticalProcesses = map[string]string{
	"systemd":         "init do sistema",
	"sshd":            "acesso remoto SSH",
	"systemd-resolve": "resolução DNS do sistema",
	"systemd-resolv":  "resolução DNS do sistema",
	"dnsmasq":         "serviço DNS/DHCP",
	"NetworkManager":  "gerenciador de rede",
	"dhclient":        "cliente DHCP",
	"dbus-daemon":     "barramento de sistema D-Bus",
	"avahi-daemon":    "descoberta de rede mDNS",
	"cupsd":           "serviço de impressão",
	"tailscaled":      "VPN Tailscale",
}

var dbProcesses = map[string]string{
	"postgres": "banco PostgreSQL",
	"mysqld":   "banco MySQL",
	"mariadbd": "banco MariaDB",
}

func cmdExeBase(lowerCmd string) string {
	for _, tok := range strings.Fields(lowerCmd) {
		if strings.Contains(tok, "=") && !strings.HasPrefix(tok, "/") && !strings.HasPrefix(tok, ".") {
			continue
		}
		if strings.HasPrefix(tok, "-") {
			continue
		}
		return filepath.Base(tok)
	}
	return ""
}

func hasCmdToken(lowerCmd string, tokens ...string) bool {
	for _, tok := range strings.Fields(lowerCmd) {
		if strings.HasPrefix(tok, "-") {
			continue
		}
		if strings.Contains(tok, "=") && !strings.HasPrefix(tok, "/") && !strings.HasPrefix(tok, ".") {
			continue
		}
		base := filepath.Base(tok)
		for _, want := range tokens {
			if tok == want || base == want {
				return true
			}
		}
	}
	return false
}

func matchesDevHint(nameOrBase, hint string) bool {
	if nameOrBase == "" || hint == "" {
		return false
	}
	if len(hint) <= 3 {
		return nameOrBase == hint
	}
	return nameOrBase == hint || strings.HasPrefix(nameOrBase, hint)
}

func matchesCmdDevHint(lowerCmd, hint string) bool {
	for _, tok := range strings.Fields(lowerCmd) {
		if strings.HasPrefix(tok, "-") {
			continue
		}
		if strings.Contains(tok, "=") && !strings.HasPrefix(tok, "/") && !strings.HasPrefix(tok, ".") {
			continue
		}
		base := filepath.Base(tok)
		if matchesDevHint(base, hint) || tok == hint {
			return true
		}
	}
	return false
}

func matchesDesktopHint(lowerName, needle string) bool {
	if needle == "code" {
		return lowerName == "code" || strings.HasPrefix(lowerName, "code-") || strings.HasPrefix(lowerName, "code ")
	}
	return strings.Contains(lowerName, needle)
}

var (
	etcServicesOnce sync.Once
	etcServicesMap  map[string]string
)

// lookupEtcServices reads /etc/services once to resolve standard OS port names.
func lookupEtcServices(port int, proto model.Protocol) string {
	etcServicesOnce.Do(func() {
		etcServicesMap = make(map[string]string)
		f, err := os.Open("/etc/services")
		if err != nil {
			return
		}
		defer f.Close()
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			parts := strings.Split(fields[1], "/")
			if len(parts) != 2 {
				continue
			}
			key := strings.ToLower(parts[1]) + ":" + parts[0]
			if _, exists := etcServicesMap[key]; !exists {
				etcServicesMap[key] = fields[0]
			}
		}
	})
	return etcServicesMap[string(proto)+":"+strconv.Itoa(port)]
}

// LookupService returns a friendly name for well-known ports.
func LookupService(port int, procName string) string {
	lower := strings.ToLower(procName)
	for _, h := range infraProcessHints {
		if strings.Contains(lower, h.needle) {
			return h.name
		}
	}
	if strings.Contains(lower, "vite") {
		return "Vite"
	}
	if strings.Contains(lower, "next") {
		return "Next.js"
	}
	if m, ok := knownServices[port]; ok {
		return m.Name
	}
	return ""
}

// Classify enriches Service, Description, ProjectHint, Category, and IsSystem/DangerWhy.
func Classify(entry *model.PortEntry) {
	lowerName := strings.ToLower(entry.Process.Name)
	lowerCmd := strings.ToLower(entry.Process.Cmdline)

	// 1. Infer project hint from Compose project or CWD.
	if entry.Container != nil && entry.Container.Project != "" {
		entry.ProjectHint = entry.Container.Project
	} else if entry.Process.CWD != "" && entry.Process.CWD != "/" {
		entry.ProjectHint = inferProjectFromCWD(entry.Process.CWD)
	}

	// 2. Container-backed port (including ambiguous matches).
	if entry.Container != nil {
		entry.Category = model.CatDocker
		if meta, ok := knownServices[entry.Port]; ok {
			entry.Service = meta.Name
			entry.Description = "container " + entry.Container.Image + " · " + meta.Description
		} else {
			entry.Service = "Docker"
			entry.Description = "container " + entry.Container.Image
		}
		return
	}
	if entry.ContainerAmbiguous {
		entry.Category = model.CatDocker
		if meta, ok := knownServices[entry.Port]; ok {
			entry.Service = meta.Name
			entry.Description = "associação de container ambígua · " + meta.Description
		} else {
			entry.Service = "Docker"
			entry.Description = "associação de container ambígua entre múltiplos containers"
		}
		return
	}

	// 3. Process-specific smart detection (cmdline tokens first for Node/Python wrappers).
	exeBase := cmdExeBase(lowerCmd)
	switch {
	case strings.Contains(lowerCmd, "http.server"):
		entry.Service = "Python HTTP"
		entry.Description = "servidor estático rápido (python -m http.server)"
		entry.Category = model.CatDev
	case hasCmdToken(lowerCmd, "vite") || matchesDevHint(lowerName, "vite"):
		entry.Service = "Vite"
		entry.Description = "servidor dev Vite com HMR"
		entry.Category = model.CatDev
	case strings.Contains(lowerCmd, "next dev") || strings.Contains(lowerCmd, "next-server"):
		entry.Service = "Next.js"
		entry.Description = "aplicação web Next.js"
		entry.Category = model.CatDev
	case hasCmdToken(lowerCmd, "uvicorn") || matchesDevHint(lowerName, "uvicorn"):
		entry.Service = "Uvicorn"
		entry.Description = "API Python ASGI (FastAPI/Starlette)"
		entry.Category = model.CatDev
	case hasCmdToken(lowerCmd, "gunicorn") || matchesDevHint(lowerName, "gunicorn"):
		entry.Service = "Gunicorn"
		entry.Description = "servidor Python WSGI (Django/Flask)"
		entry.Category = model.CatDev
	case hasCmdToken(lowerCmd, "astro") || matchesDevHint(lowerName, "astro"):
		entry.Service = "Astro"
		entry.Description = "servidor dev Astro"
		entry.Category = model.CatDev
	case hasCmdToken(lowerCmd, "storybook") || matchesDevHint(lowerName, "storybook"):
		entry.Service = "Storybook"
		entry.Description = "catálogo de componentes UI"
		entry.Category = model.CatDev
	case strings.Contains(lowerCmd, "prisma studio"):
		entry.Service = "Prisma Studio"
		entry.Description = "interface visual do banco Prisma"
		entry.Category = model.CatDev
	case hasCmdToken(lowerCmd, "air") || lowerName == "air":
		entry.Service = "Go / Air"
		entry.Description = "servidor Go com hot reload"
		entry.Category = model.CatDev
	}

	if entry.Service == "" {
		for _, h := range infraProcessHints {
			if strings.Contains(lowerName, h.needle) || (exeBase != "" && strings.Contains(exeBase, h.needle)) {
				entry.Service = h.name
				entry.Description = h.desc
				entry.Category = model.CatInfra
				break
			}
		}
	}

	if entry.Service == "" {
		for _, h := range desktopProcessHints {
			if matchesDesktopHint(lowerName, h.needle) {
				entry.Service = h.name
				entry.Description = h.desc
				entry.Category = model.CatSystem
				break
			}
		}
	}

	// 4. Known port catalog.
	if meta, ok := knownServices[entry.Port]; ok {
		if entry.Service == "" {
			entry.Service = meta.Name
		}
		if entry.Description == "" {
			entry.Description = meta.Description
		}
		if entry.Category == "" {
			entry.Category = meta.Category
		}
	}

	// 5. Fallback to /etc/services for OS standard ports.
	if entry.Service == "" {
		if osSvc := lookupEtcServices(entry.Port, entry.Protocol); osSvc != "" {
			entry.Service = strings.ToUpper(osSvc)
			entry.Description = "serviço padrão listado em /etc/services"
		}
	}

	// 6. Safety flags for system / privileged sockets and database processes.
	if entry.Process.PID == 1 {
		entry.Process.IsSystem = true
		entry.Process.DangerWhy = "PID 1 (init do sistema)"
	} else if why, ok := criticalProcesses[entry.Process.Name]; ok {
		entry.Process.IsSystem = true
		entry.Process.DangerWhy = why
	} else if why, ok := dbProcesses[entry.Process.Name]; ok {
		entry.Process.DangerWhy = why
	} else if entry.Port < 1024 {
		entry.Process.IsSystem = true
		entry.Process.DangerWhy = "porta privilegiada (< 1024)"
	}

	if entry.Process.IsSystem && entry.Category == "" {
		entry.Category = model.CatSystem
	}

	// 7. Dev process heuristic if still unclassified.
	if entry.Category == "" {
		for _, hint := range devProcessHints {
			if matchesDevHint(lowerName, hint) || matchesCmdDevHint(lowerCmd, hint) {
				entry.Category = model.CatDev
				if entry.Description == "" {
					entry.Description = "processo de desenvolvimento (" + entry.Process.Name + ")"
				}
				break
			}
		}
	}

	// 8. Port range fallback descriptions (never leave user staring at blank "-").
	if entry.Category == "" {
		if isDevPort(entry.Port) {
			entry.Category = model.CatDev
		} else {
			entry.Category = model.CatSystem
		}
	}
	if entry.Description == "" {
		switch {
		case entry.Process.Unknown && entry.Port >= 32768:
			entry.Description = "porta efêmera/interna (rode sudo porthavn p/ ver PID)"
		case entry.Process.Unknown:
			entry.Description = "processo protegido (rode sudo porthavn p/ ver PID)"
		case entry.Port >= 32768 && entry.Port <= 60999:
			entry.Description = "porta dinâmica/efêmera alocada pelo processo"
		case entry.Category == model.CatDev:
			entry.Description = "serviço local de desenvolvimento"
		default:
			entry.Description = "serviço em escuta no sistema"
		}
	}
}

func inferProjectFromCWD(cwd string) string {
	clean := filepath.Clean(cwd)
	base := filepath.Base(clean)
	switch base {
	case "", ".", "/", "home", "root", "tmp", "var", "usr", "bin", "etc", "opt":
		return ""
	}
	return base
}

func isDevPort(port int) bool {
	return (port >= 3000 && port <= 3999) ||
		(port >= 4000 && port <= 4999) ||
		(port >= 5000 && port <= 5999) ||
		(port >= 8000 && port <= 8999) ||
		(port >= 9000 && port <= 9999)
}
