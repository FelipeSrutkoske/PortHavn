package ports

import (
	"strings"

	"gatewatch/internal/model"
)

var knownServices = map[int]string{
	21:    "FTP",
	22:    "SSH",
	25:    "SMTP",
	53:    "DNS",
	80:    "HTTP",
	110:   "POP3",
	143:   "IMAP",
	443:   "HTTPS",
	631:   "CUPS",
	1080:  "SOCKS",
	1433:  "MSSQL",
	1521:  "Oracle",
	2375:  "Docker",
	2376:  "Docker TLS",
	3000:  "Dev Web",
	3001:  "Dev Web",
	3306:  "MySQL",
	3389:  "RDP",
	4000:  "Dev API",
	4200:  "Angular",
	4321:  "Astro",
	5000:  "Flask/Dev",
	5001:  "Dev API",
	5173:  "Vite",
	5174:  "Vite",
	5432:  "PostgreSQL",
	5433:  "PostgreSQL",
	5672:  "RabbitMQ",
	6006:  "Storybook",
	6379:  "Redis",
	6443:  "K8s API",
	7000:  "Dev",
	8000:  "HTTP Dev",
	8001:  "HTTP Dev",
	8080:  "HTTP Alt",
	8081:  "HTTP Alt",
	8443:  "HTTPS Alt",
	8765:  "Dev",
	8888:  "Jupyter",
	9000:  "App/PHP/MinIO",
	9090:  "Prometheus",
	9200:  "Elasticsearch",
	9229:  "Node Debug",
	11434: "Ollama",
	15672: "RabbitMQ UI",
	27017: "MongoDB",
}

var devProcessHints = []string{
	"node", "npm", "pnpm", "yarn", "bun", "deno", "vite", "next", "nuxt",
	"python", "uvicorn", "gunicorn", "flask", "django", "fastapi", "celery",
	"go", "air", "dlv", "cargo", "rustc", "java", "gradle", "mvn",
	"ruby", "rails", "puma", "php", "artisan", "dotnet", "elixir", "beam",
	"esbuild", "webpack", "rollup", "turbo", "ts-node", "tsx", "nodemon",
}

var criticalProcesses = map[string]string{
	"systemd":        "init do sistema",
	"sshd":           "acesso remoto SSH",
	"systemd-resolv": "resolução DNS do sistema",
	"dnsmasq":        "serviço DNS/DHCP",
	"NetworkManager": "gerenciador de rede",
	"dhclient":       "cliente DHCP",
	"dbus-daemon":    "barramento de sistema D-Bus",
	"avahi-daemon":   "descoberta de rede mDNS",
	"cupsd":          "serviço de impressão",
	"postgres":       "banco PostgreSQL",
	"mysqld":         "banco MySQL",
}

// LookupService returns a friendly name for well-known ports.
func LookupService(port int, procName string) string {
	lower := strings.ToLower(procName)
	switch {
	case strings.Contains(lower, "vite"):
		return "Vite"
	case strings.Contains(lower, "next"):
		return "Next.js"
	case strings.Contains(lower, "postgres"):
		return "PostgreSQL"
	case strings.Contains(lower, "redis"):
		return "Redis"
	case strings.Contains(lower, "mongod"):
		return "MongoDB"
	case strings.Contains(lower, "nginx"):
		return "Nginx"
	case strings.Contains(lower, "ollama"):
		return "Ollama"
	}
	return knownServices[port]
}

// Classify sets Category and IsSystem/DangerWhy metadata on a PortEntry.
func Classify(entry *model.PortEntry) {
	if entry.Service == "" {
		entry.Service = LookupService(entry.Port, entry.Process.Name)
	}

	if entry.Container != nil {
		entry.Category = model.CatDocker
		return
	}

	if entry.Process.PID == 1 {
		entry.Process.IsSystem = true
		entry.Process.DangerWhy = "PID 1 (init do sistema)"
	} else if why, ok := criticalProcesses[entry.Process.Name]; ok && entry.Port < 1024 {
		entry.Process.IsSystem = true
		entry.Process.DangerWhy = why
	} else if entry.Port < 1024 {
		entry.Process.IsSystem = true
		entry.Process.DangerWhy = "porta privilegiada (< 1024)"
	}

	if entry.Process.IsSystem {
		entry.Category = model.CatSystem
		return
	}

	lowerName := strings.ToLower(entry.Process.Name)
	lowerCmd := strings.ToLower(entry.Process.Cmdline)
	for _, hint := range devProcessHints {
		if strings.Contains(lowerName, hint) || strings.Contains(lowerCmd, hint) {
			entry.Category = model.CatDev
			return
		}
	}

	if isDevPort(entry.Port) {
		entry.Category = model.CatDev
		return
	}

	entry.Category = model.CatSystem
}

func isDevPort(port int) bool {
	return (port >= 3000 && port <= 3999) ||
		(port >= 4000 && port <= 4999) ||
		(port >= 5000 && port <= 5999) ||
		(port >= 8000 && port <= 8999) ||
		(port >= 9000 && port <= 9999) ||
		port == 6379 || port == 27017 || port == 11434
}
