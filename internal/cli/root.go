package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"havn/internal/config"
	"havn/internal/model"
	"havn/internal/ports"
	"havn/internal/tui"
)

// Version, Commit, Date, and Repo can be overridden at build time via -ldflags.
var (
	Version = "0.1.0"
	Commit  = "dev"
	Date    = ""
	Repo    = "FelipeSrutkoske/Havn"
)

// Execute runs the Havn root command.
func Execute() error {
	return newRootCmd().Execute()
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:     "havn [porta]",
		Short:   "Descubra, inspecione e libere portas ocupadas com uma TUI moderna",
		Long:    "Havn resolve a dor de 'porta ocupada, parando serviço': abre uma TUI em Charmbracelet sem argumentos, ou responde direto com havn <porta> / who / ls / kill / free / wait.",
		Version: Version,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				port, err := parsePort(args[0])
				if err != nil {
					return err
				}
				return runWho(port, "", false)
			}
			return tui.Run(tui.Options{
				InitialTab: model.CatAll,
			})
		},
	}

	root.AddCommand(
		newListCmd(),
		newWhoCmd(),
		newInspectCmd(),
		newKillCmd(),
		newFreeCmd(),
		newWaitCmd(),
		newWatchCmd(),
		newUpdateCmd(),
	)
	return root
}

func newListCmd() *cobra.Command {
	var (
		flagTCP    bool
		flagUDP    bool
		flagDev    bool
		flagDocker bool
		flagInfra  bool
		flagSystem bool
		flagPinned bool
		flagJSON   bool
		flagSearch string
		flagSort   string
	)
	cmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "Lista todas as portas em escuta",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			snap, err := ports.NewSystemScanner().Scan(ctx)
			if err != nil {
				return err
			}
			cfg := config.Load()
			ports.ApplyPinned(snap.Entries, cfg.PinnedSet())

			cat := model.CatAll
			switch {
			case flagDev:
				cat = model.CatDev
			case flagDocker:
				cat = model.CatDocker
			case flagInfra:
				cat = model.CatInfra
			case flagSystem:
				cat = model.CatSystem
			case flagPinned:
				cat = model.CatPinned
			case flagTCP:
				cat = model.CatTCP
			case flagUDP:
				cat = model.CatUDP
			}
			entries := ports.FilterEntries(snap.Entries, cat, flagSearch)
			ports.SortEntries(entries, parseSortMode(flagSort), false)

			if flagJSON {
				return printJSON(entries)
			}
			if len(entries) == 0 {
				fmt.Println("Nenhuma porta encontrada.")
				return nil
			}
			tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "PORTA\tPROT\tO QUE É\tPROCESSO\tPID\tALCANCE\tMEM\tUPTIME")
			for _, e := range entries {
				pid := "-"
				if e.Process.PID > 0 {
					pid = strconv.Itoa(e.Process.PID)
				}
				what := e.DisplayName()
				if e.Container != nil && e.Service != "" && e.Service != "Docker" {
					what = e.Container.Name + " · " + e.Service
				} else if e.Service != "" && e.ProjectHint != "" && e.Category == model.CatDev {
					what = e.Service + " · " + e.ProjectHint
				} else if e.Service != "" && !e.Process.Unknown {
					what = e.Service
				}
				proc := e.Process.Name
				if proc == "" {
					proc = "protegido"
				}
				up := e.Process.Uptime
				if up == "" {
					up = "-"
				}
				pin := ""
				if e.Pinned {
					pin = "★"
				}
				fmt.Fprintf(tw, "%s%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
					pin, e.Port, strings.ToUpper(string(e.Protocol)), what, proc, pid, e.Exposure(), model.FormatMemory(e.Process.MemoryKB), up)
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			if snap.Warning != "" {
				fmt.Fprintf(os.Stderr, "aviso: %s\n", snap.Warning)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&flagTCP, "tcp", false, "Mostrar apenas TCP")
	cmd.Flags().BoolVar(&flagUDP, "udp", false, "Mostrar apenas UDP")
	cmd.Flags().BoolVar(&flagDev, "dev", false, "Mostrar apenas portas de desenvolvimento")
	cmd.Flags().BoolVar(&flagDocker, "docker", false, "Mostrar apenas containers Docker")
	cmd.Flags().BoolVar(&flagInfra, "infra", false, "Mostrar apenas bancos/cache/infraestrutura")
	cmd.Flags().BoolVar(&flagSystem, "system", false, "Mostrar apenas portas do sistema")
	cmd.Flags().BoolVar(&flagPinned, "pinned", false, "Mostrar apenas portas fixadas")
	cmd.Flags().StringVarP(&flagSearch, "search", "q", "", "Filtrar por texto")
	cmd.Flags().StringVar(&flagSort, "sort", "relevance", "Ordenar por: relevance, port, pid, process, mem, uptime")
	cmd.Flags().BoolVar(&flagJSON, "json", false, "Saída em JSON")
	return cmd
}

func newWhoCmd() *cobra.Command {
	var (
		flagProto string
		flagJSON  bool
	)
	cmd := &cobra.Command{
		Use:     "who <porta>",
		Aliases: []string{"find", "check"},
		Short:   "Mostra o que está ocupando uma porta específica",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			port, err := parsePort(args[0])
			if err != nil {
				return err
			}
			return runWho(port, parseProto(flagProto), flagJSON)
		},
	}
	cmd.Flags().StringVar(&flagProto, "proto", "", "Protocolo: tcp ou udp")
	cmd.Flags().BoolVar(&flagJSON, "json", false, "Saída em JSON")
	return cmd
}

func runWho(port int, proto model.Protocol, asJSON bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap, err := ports.NewSystemScanner().Scan(ctx)
	if err != nil {
		return err
	}
	matches := ports.FindByPort(snap.Entries, port, proto)
	if asJSON {
		return printJSON(matches)
	}
	if len(matches) == 0 {
		fmt.Printf("Porta %d está livre.\n", port)
		return nil
	}
	for _, e := range matches {
		pid := "indisponível"
		if e.Process.PID > 0 {
			pid = strconv.Itoa(e.Process.PID)
		}
		line := fmt.Sprintf("Porta %d/%s  →  %s (PID %s) em %s",
			e.Port, strings.ToUpper(string(e.Protocol)), e.DisplayName(), pid, e.Address)
		if e.Container != nil {
			line += fmt.Sprintf("  [docker: %s]", e.Container.Image)
		}
		fmt.Println(line)
		if e.Description != "" {
			fmt.Printf("  info: %s\n", e.Description)
		}
		if e.Process.CWD != "" {
			fmt.Printf("  dir: %s\n", e.Process.CWD)
		}
		if e.Process.Cmdline != "" {
			fmt.Printf("  cmd: %s\n", e.Process.Cmdline)
		}
		if e.Process.User != "" || e.Process.MemoryKB > 0 || e.Process.Uptime != "" {
			fmt.Printf("  proc: user=%s mem=%s uptime=%s alcance=%s\n",
				emptyDash(e.Process.User), model.FormatMemory(e.Process.MemoryKB), emptyDash(e.Process.Uptime), e.Exposure())
		}
	}
	return nil
}

func newInspectCmd() *cobra.Command {
	var (
		flagProto string
		flagJSON  bool
	)
	cmd := &cobra.Command{
		Use:   "inspect <porta>",
		Short: "Exibe detalhes completos do processo/container na porta",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			port, err := parsePort(args[0])
			if err != nil {
				return err
			}
			return runWho(port, parseProto(flagProto), flagJSON)
		},
	}
	cmd.Flags().StringVar(&flagProto, "proto", "", "Protocolo: tcp ou udp")
	cmd.Flags().BoolVar(&flagJSON, "json", false, "Saída em JSON")
	return cmd
}

func newKillCmd() *cobra.Command {
	var (
		flagForce  bool
		flagYes    bool
		flagTree   bool
		flagDocker bool
		flagProto  string
		flagJSON   bool
	)
	cmd := &cobra.Command{
		Use:     "kill <porta>",
		Aliases: []string{"stop", "free-port"},
		Short:   "Encerra o processo ou container que está ocupando uma porta",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			port, err := parsePort(args[0])
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			snap, err := ports.NewSystemScanner().Scan(ctx)
			if err != nil {
				return err
			}
			matches := ports.FindByPort(snap.Entries, port, parseProto(flagProto))
			if len(matches) == 0 {
				if flagJSON {
					return printJSON([]model.KillResult{})
				}
				fmt.Printf("Porta %d já está livre.\n", port)
				return nil
			}

			// Deduplicate by PID/container so we don't signal dual-stack sockets twice.
			targets := dedupeKillTargets(matches)

			if !flagYes && !flagJSON {
				fmt.Printf("Encontrado na porta %d:\n", port)
				for _, t := range targets {
					fmt.Printf("  - %s (PID %d, %s)\n", t.DisplayName(), t.Process.PID, t.Address)
					if t.Process.IsSystem && t.Process.DangerWhy != "" {
						fmt.Printf("    aviso: processo de sistema (%s)\n", t.Process.DangerWhy)
					}
				}
				sig := "SIGTERM"
				if flagForce {
					sig = "SIGKILL"
				}
				fmt.Printf("Enviar %s? [s/N]: ", sig)
				reader := bufio.NewReader(os.Stdin)
				answer, _ := reader.ReadString('\n')
				answer = strings.TrimSpace(strings.ToLower(answer))
				if answer != "s" && answer != "sim" && answer != "y" && answer != "yes" {
					fmt.Println("Cancelado.")
					return nil
				}
			}

			results := make([]model.KillResult, 0, len(targets))
			anyFailed := false
			for _, t := range targets {
				useDocker := (flagDocker || t.Container != nil) && t.Container != nil
				res := ports.KillEntry(ctx, t, ports.KillOptions{
					Force:     flagForce,
					Tree:      flagTree && !useDocker,
					UseDocker: useDocker,
				})
				results = append(results, res)
				if !res.Released {
					anyFailed = true
				}
				if !flagJSON {
					fmt.Println(res.Message)
				}
			}
			if flagJSON {
				return printJSON(results)
			}
			if anyFailed {
				return fmt.Errorf("nem todos os alvos liberaram a porta %d", port)
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&flagForce, "force", "9", false, "Usar SIGKILL / docker kill")
	cmd.Flags().BoolVarP(&flagYes, "yes", "y", false, "Não pedir confirmação")
	cmd.Flags().BoolVar(&flagTree, "tree", false, "Encerrar também processos filhos")
	cmd.Flags().BoolVar(&flagDocker, "docker", false, "Preferir docker stop/kill quando aplicável")
	cmd.Flags().StringVar(&flagProto, "proto", "", "Protocolo: tcp ou udp")
	cmd.Flags().BoolVar(&flagJSON, "json", false, "Saída em JSON")
	return cmd
}

func newFreeCmd() *cobra.Command {
	var (
		flagEnd   int
		flagCount int
		flagJSON  bool
	)
	cmd := &cobra.Command{
		Use:   "free [porta-inicial]",
		Short: "Encontra a(s) próxima(s) porta(s) TCP livre(s)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			start := 3000
			if len(args) == 1 {
				p, err := parsePort(args[0])
				if err != nil {
					return err
				}
				start = p
			}
			free := ports.FindFreePorts(start, flagEnd, flagCount, nil)
			if flagJSON {
				return printJSON(free)
			}
			if len(free) == 0 {
				return fmt.Errorf("nenhuma porta livre encontrada entre %d e %d", start, flagEnd)
			}
			for _, p := range free {
				fmt.Println(p)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&flagEnd, "end", 65535, "Porta final da busca")
	cmd.Flags().IntVarP(&flagCount, "count", "n", 1, "Quantidade de portas livres para retornar")
	cmd.Flags().BoolVar(&flagJSON, "json", false, "Saída em JSON")
	return cmd
}

func newWaitCmd() *cobra.Command {
	var (
		flagUntil   string
		flagTimeout time.Duration
	)
	cmd := &cobra.Command{
		Use:   "wait <porta>",
		Short: "Aguarda até uma porta ficar livre ou em escuta",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			port, err := parsePort(args[0])
			if err != nil {
				return err
			}
			untilFree := true
			switch strings.ToLower(flagUntil) {
			case "free", "livre", "closed":
				untilFree = true
			case "open", "listen", "up", "aberta":
				untilFree = false
			default:
				return fmt.Errorf("valor inválido para --until: %q (use free ou open)", flagUntil)
			}
			ctx, cancel := context.WithTimeout(context.Background(), flagTimeout)
			defer cancel()
			if err := ports.WaitForPort(ctx, port, untilFree, 200*time.Millisecond); err != nil {
				return err
			}
			state := "livre"
			if !untilFree {
				state = "em escuta"
			}
			fmt.Printf("Porta %d está %s.\n", port, state)
			return nil
		},
	}
	cmd.Flags().StringVar(&flagUntil, "until", "free", "Condição: free ou open")
	cmd.Flags().DurationVar(&flagTimeout, "timeout", 30*time.Second, "Tempo máximo de espera")
	return cmd
}

func newWatchCmd() *cobra.Command {
	var (
		flagDev    bool
		flagDocker bool
	)
	cmd := &cobra.Command{
		Use:   "watch [porta]",
		Short: "Abre a TUI focada em uma porta ou filtro",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := ""
			if len(args) == 1 {
				query = args[0]
			}
			tab := model.CatAll
			if flagDev {
				tab = model.CatDev
			} else if flagDocker {
				tab = model.CatDocker
			}
			return tui.Run(tui.Options{
				InitialQuery: query,
				InitialTab:   tab,
			})
		},
	}
	cmd.Flags().BoolVar(&flagDev, "dev", false, "Iniciar na aba Dev")
	cmd.Flags().BoolVar(&flagDocker, "docker", false, "Iniciar na aba Docker")
	return cmd
}

func dedupeKillTargets(entries []model.PortEntry) []model.PortEntry {
	seen := make(map[string]bool)
	out := make([]model.PortEntry, 0, len(entries))
	for _, e := range entries {
		key := fmt.Sprintf("pid:%d", e.Process.PID)
		if e.Container != nil && e.Container.Name != "" {
			key = "container:" + e.Container.Name
		} else if e.Process.PID <= 0 {
			key = e.Key()
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	return out
}

func parsePort(s string) (int, error) {
	p, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("porta inválida: %q (informe um número entre 1 e 65535)", s)
	}
	return p, nil
}

func parseProto(s string) model.Protocol {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "tcp":
		return model.ProtoTCP
	case "udp":
		return model.ProtoUDP
	default:
		return ""
	}
}

func parseSortMode(s string) model.SortMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "port", "porta":
		return model.SortPort
	case "pid":
		return model.SortPID
	case "process", "name", "proc":
		return model.SortProcess
	case "mem", "memory":
		return model.SortMemory
	case "uptime", "time":
		return model.SortUptime
	default:
		return model.SortRelevance
	}
}

func emptyDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
