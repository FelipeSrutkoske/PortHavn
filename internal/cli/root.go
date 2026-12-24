package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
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

type cliDeps struct {
	newScanner    func() ports.Scanner
	killEntry     func(ctx context.Context, entry model.PortEntry, opts ports.KillOptions) model.KillResult
	inspectTree   func(pid int) ports.TreeResult
	enrichProc    func(p *model.ProcessInfo)
	findFreePorts func(start, end, count int, occupied map[int]bool) []int
	waitForPort   func(ctx context.Context, port int, untilFree bool, interval time.Duration) error
}

func defaultDeps() cliDeps {
	return cliDeps{
		newScanner:    func() ports.Scanner { return ports.NewSystemScanner() },
		killEntry:     ports.KillEntry,
		inspectTree:   ports.InspectTree,
		enrichProc:    ports.EnrichFromProc,
		findFreePorts: ports.FindFreePorts,
		waitForPort:   ports.WaitForPort,
	}
}

type killErrorJSON struct {
	Error   string            `json:"error"`
	Code    string            `json:"code"`
	Port    int               `json:"port"`
	Targets []model.PortEntry `json:"targets,omitempty"`
}

// Execute runs the Havn root command.
func Execute() error {
	return newRootCmd().Execute()
}

func newRootCmd() *cobra.Command {
	return newRootCmdWithDeps(defaultDeps())
}

func newRootCmdWithDeps(deps cliDeps) *cobra.Command {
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
				return runWho(cmd, deps, port, "", false)
			}
			return tui.Run(tui.Options{
				InitialTab: model.CatAll,
			})
		},
	}

	root.AddCommand(
		newListCmd(deps),
		newWhoCmd(deps),
		newInspectCmd(deps),
		newKillCmd(deps),
		newDiffCmd(deps),
		newFreeCmd(deps),
		newWaitCmd(deps),
		newWatchCmd(),
		newUpdateCmd(),
	)
	return root
}

func newListCmd(deps cliDeps) *cobra.Command {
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
			snap, err := deps.newScanner().Scan(ctx)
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
				return printJSONTo(cmd.OutOrStdout(), entries)
			}
			if len(entries) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "Nenhuma porta encontrada.")
				return nil
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "PORTA\tPROT\tO QUE É\tPROCESSO\tPID\tALCANCE\tMEM\tUPTIME")
			for _, e := range entries {
				pid := "-"
				if e.Process.PID > 0 {
					pid = strconv.Itoa(e.Process.PID)
					if len(e.ExtraPIDs) > 0 {
						pid += fmt.Sprintf("+%d", len(e.ExtraPIDs))
					}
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
				fmt.Fprintf(cmd.ErrOrStderr(), "aviso: %s\n", snap.Warning)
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

func newWhoCmd(deps cliDeps) *cobra.Command {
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
			cmd.SilenceUsage = true
			port, err := parsePort(args[0])
			if err != nil {
				return err
			}
			proto, err := parseProtoFlag(cmd, flagProto)
			if err != nil {
				return err
			}
			return runWho(cmd, deps, port, proto, flagJSON)
		},
	}
	cmd.Flags().StringVar(&flagProto, "proto", "", "Protocolo: tcp ou udp")
	cmd.Flags().BoolVar(&flagJSON, "json", false, "Saída em JSON")
	return cmd
}

func runWho(cmd *cobra.Command, deps cliDeps, port int, proto model.Protocol, asJSON bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap, err := deps.newScanner().Scan(ctx)
	if err != nil {
		return err
	}
	matches := ports.FindByPort(snap.Entries, port, proto)
	if asJSON {
		return printJSONTo(cmd.OutOrStdout(), matches)
	}
	out := cmd.OutOrStdout()
	if len(matches) == 0 {
		fmt.Fprintf(out, "Porta %d está livre.\n", port)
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
		fmt.Fprintln(out, line)
		if len(e.ExtraPIDs) > 0 {
			fmt.Fprintf(out, "  donos adicionais: %s\n", formatPIDs(e.ExtraPIDs))
		}
		if e.ContainerAmbiguous {
			fmt.Fprintf(out, "  aviso: associação de container ambígua (%s)\n", formatCandidates(e.ContainerCandidates))
		}
		if e.Description != "" {
			fmt.Fprintf(out, "  info: %s\n", e.Description)
		}
		if e.Process.CWD != "" {
			fmt.Fprintf(out, "  dir: %s\n", e.Process.CWD)
		}
		if e.Process.Cmdline != "" {
			fmt.Fprintf(out, "  cmd: %s\n", e.Process.Cmdline)
		}
		if e.Process.User != "" || e.Process.MemoryKB > 0 || e.Process.Uptime != "" {
			fmt.Fprintf(out, "  proc: user=%s mem=%s uptime=%s alcance=%s\n",
				emptyDash(e.Process.User), model.FormatMemory(e.Process.MemoryKB), emptyDash(e.Process.Uptime), e.Exposure())
		}
	}
	return nil
}

func newInspectCmd(deps cliDeps) *cobra.Command {
	var (
		flagProto string
		flagJSON  bool
	)
	cmd := &cobra.Command{
		Use:   "inspect <porta>",
		Short: "Exibe detalhes completos do processo/container na porta",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			port, err := parsePort(args[0])
			if err != nil {
				return err
			}
			proto, err := parseProtoFlag(cmd, flagProto)
			if err != nil {
				return err
			}
			return runWho(cmd, deps, port, proto, flagJSON)
		},
	}
	cmd.Flags().StringVar(&flagProto, "proto", "", "Protocolo: tcp ou udp")
	cmd.Flags().BoolVar(&flagJSON, "json", false, "Saída em JSON")
	return cmd
}

func newKillCmd(deps cliDeps) *cobra.Command {
	var (
		flagForce  bool
		flagYes    bool
		flagTree   bool
		flagDocker bool
		flagProto  string
		flagJSON   bool
		flagPIDs   []int
		flagAll    bool
		flagDryRun bool
	)
	cmd := &cobra.Command{
		Use:     "kill <porta>",
		Aliases: []string{"stop", "free-port"},
		Short:   "Encerra (ou simula com --dry-run) o processo ou container que está ocupando uma porta",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			port, err := parsePort(args[0])
			if err != nil {
				return err
			}
			proto, err := parseProtoFlag(cmd, flagProto)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()

			scanner := deps.newScanner()
			plan, targets, errCode, err := prepareKillPlan(ctx, deps, scanner, port, proto, flagPIDs, flagForce, flagTree, flagDocker, flagDryRun)
			if err != nil {
				if flagJSON {
					if jErr := printJSONTo(out, killErrorJSON{
						Error:   err.Error(),
						Code:    errCode,
						Port:    port,
						Targets: targets,
					}); jErr != nil {
						return jErr
					}
				}
				return err
			}

			if len(plan.Targets) == 0 {
				if flagDryRun {
					if flagJSON {
						return printJSONTo(out, plan)
					}
					fmt.Fprintf(out, "Simulação: porta %d já está livre (nenhum sinal seria enviado).\n", port)
					return nil
				}
				if flagJSON {
					return printJSONTo(out, []model.KillResult{})
				}
				fmt.Fprintf(out, "Porta %d já está livre.\n", port)
				return nil
			}

			if flagDryRun {
				if flagJSON {
					return printJSONTo(out, plan)
				}
				printKillPlan(out, plan)
				return nil
			}

			for _, pt := range plan.Targets {
				if pt.ContainerAmbiguous {
					msg := fmt.Sprintf("associação de container ambígua na porta %d (%s); ação automática recusada",
						port, formatCandidates(pt.ContainerCandidates))
					if flagJSON {
						if jErr := printJSONTo(out, killErrorJSON{
							Error:   msg,
							Code:    "ambiguous_container",
							Port:    port,
							Targets: targets,
						}); jErr != nil {
							return jErr
						}
					}
					return fmt.Errorf("%s", msg)
				}
			}

			if flagJSON && !flagYes {
				msg := fmt.Sprintf("confirmação necessária: informe --yes para encerrar a porta %d com --json", port)
				if jErr := printJSONTo(out, killErrorJSON{
					Error:   msg,
					Code:    "confirmation_required",
					Port:    port,
					Targets: targets,
				}); jErr != nil {
					return jErr
				}
				return fmt.Errorf("%s", msg)
			}

			if flagYes && len(plan.Targets) > 1 && len(flagPIDs) == 0 && !flagAll {
				msg := fmt.Sprintf("múltiplos donos na porta %d (%s); informe --pid, --proto ou --all",
					port, formatTargetSummary(targets))
				if flagJSON {
					if jErr := printJSONTo(out, killErrorJSON{
						Error:   msg,
						Code:    "multiple_owners",
						Port:    port,
						Targets: targets,
					}); jErr != nil {
						return jErr
					}
				}
				return fmt.Errorf("%s", msg)
			}

			selected := plan.Targets
			if !flagYes {
				fmt.Fprintf(out, "Encontrado na porta %d:\n", port)
				for i, pt := range plan.Targets {
					label := "-"
					if len(plan.Targets) > 1 {
						label = fmt.Sprintf("[%d]", i+1)
					}
					printPlanTargetLine(out, label, pt)
				}

				reader := bufio.NewReader(cmd.InOrStdin())
				if len(plan.Targets) == 1 {
					if plan.Targets[0].Action == "blocked" {
						reason := plan.Targets[0].BlockedReason
						if reason == "" {
							reason = fmt.Sprintf("ação bloqueada para a porta %d", port)
						}
						return fmt.Errorf("%s", reason)
					}
					fmt.Fprintf(out, "Enviar %s? [s/N]: ", plan.Targets[0].Action)
					answer, _ := reader.ReadString('\n')
					answer = strings.TrimSpace(strings.ToLower(answer))
					if answer != "s" && answer != "sim" && answer != "y" && answer != "yes" {
						fmt.Fprintln(out, "Cancelado.")
						return nil
					}
				} else {
					fmt.Fprint(out, "Selecione os alvos (ex: 1, 1,2, todos) [cancelar]: ")
					answer, _ := reader.ReadString('\n')
					chosenIdx, cancelled, selErr := parseSelectionIndices(answer, len(plan.Targets))
					if selErr != nil {
						return selErr
					}
					if cancelled {
						fmt.Fprintln(out, "Cancelado.")
						return nil
					}
					selected = make([]ports.KillTargetPlan, 0, len(chosenIdx))
					for _, idx := range chosenIdx {
						selected = append(selected, plan.Targets[idx])
					}
				}
			}

			results := make([]model.KillResult, 0, len(selected))
			anyFailed := false
			for i, pt := range selected {
				res := deps.killEntry(ctx, pt.Entry, ports.KillOptions{
					Force:     flagForce,
					Tree:      pt.Tree,
					UseDocker: pt.UseDocker,
					Scanner:   scanner,
				})
				results = append(results, res)
				hasLaterSameSocket := false
				if !res.Released {
					for _, later := range selected[i+1:] {
						if ports.SameSocket(later.Entry, pt.Entry) {
							hasLaterSameSocket = true
							break
						}
					}
				}
				if res.Error != "" || res.Changed || res.State == "blocked" || res.State == "indeterminate" {
					anyFailed = true
				} else if !res.Released && !hasLaterSameSocket {
					anyFailed = true
				}
				if !flagJSON {
					fmt.Fprintln(out, res.Message)
				}
			}
			if flagJSON {
				if err := printJSONTo(out, results); err != nil {
					return err
				}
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
	cmd.Flags().IntSliceVar(&flagPIDs, "pid", nil, "Selecionar PID(s) específico(s) quando houver múltiplos donos")
	cmd.Flags().BoolVar(&flagAll, "all", false, "Encerrar todos os donos quando houver múltiplos alvos com --yes")
	cmd.Flags().BoolVar(&flagDryRun, "dry-run", false, "Simula o encerramento mostrando alvos e dependências sem emitir sinais")
	return cmd
}

func prepareKillPlan(
	ctx context.Context,
	deps cliDeps,
	scanner ports.Scanner,
	port int,
	proto model.Protocol,
	flagPIDs []int,
	force, tree, docker, dryRun bool,
) (ports.KillPlan, []model.PortEntry, string, error) {
	snap, err := scanner.Scan(ctx)
	if err != nil {
		return ports.KillPlan{}, nil, "scan_failed", err
	}
	matches := ports.FindByPort(snap.Entries, port, proto)
	targets := dedupeKillTargets(expandKillOwners(matches, deps.enrichProc))
	if len(flagPIDs) > 0 {
		selected, selErr := filterTargetsByPID(targets, flagPIDs)
		if selErr != nil {
			return ports.KillPlan{}, targets, "invalid_pid_selection", selErr
		}
		targets = selected
	}

	planTargets := make([]ports.KillTargetPlan, 0, len(targets))
	var warnings []string
	for _, t := range targets {
		useDocker := (docker || t.Container != nil) && t.Container != nil && !t.ContainerAmbiguous
		pt := ports.BuildTargetPlan(t, ports.KillOptions{
			Force:     force,
			Tree:      tree && !useDocker,
			UseDocker: useDocker,
		}, deps.inspectTree)
		if pt.Warning != "" {
			warnings = append(warnings, pt.Warning)
		}
		planTargets = append(planTargets, pt)
	}

	return ports.KillPlan{
		Port:        port,
		Protocol:    proto,
		DryRun:      dryRun,
		Fingerprint: ports.ComputeKillPlanFingerprint(planTargets),
		Targets:     planTargets,
		Warnings:    warnings,
	}, targets, "", nil
}

func printKillPlan(out io.Writer, plan ports.KillPlan) {
	fmt.Fprintf(out, "Simulação para porta %d (nenhum sinal emitido):\n", plan.Port)
	for i, pt := range plan.Targets {
		label := "-"
		if len(plan.Targets) > 1 {
			label = fmt.Sprintf("[%d]", i+1)
		}
		printPlanTargetLine(out, label, pt)
		fmt.Fprintf(out, "    ação: %s\n", pt.Action)
	}
	fmt.Fprintf(out, "Fingerprint do plano: %s\n", plan.Fingerprint)
}

func printPlanTargetLine(out io.Writer, label string, pt ports.KillTargetPlan) {
	if pt.Container != nil && pt.UseDocker {
		fmt.Fprintf(out, "  %s %s (container %s, PID %d, %s/%s)\n",
			label, pt.DisplayName, pt.Container.ID, pt.PID, strings.ToUpper(string(pt.Protocol)), pt.Address)
	} else {
		fmt.Fprintf(out, "  %s %s (PID %d, %s/%s)\n",
			label, pt.DisplayName, pt.PID, strings.ToUpper(string(pt.Protocol)), pt.Address)
	}
	if pt.IsSystem && pt.DangerReason != "" {
		fmt.Fprintf(out, "    aviso: processo de sistema (%s)\n", pt.DangerReason)
	}
	if pt.ContainerAmbiguous {
		fmt.Fprintf(out, "    aviso: associação de container ambígua (%s)\n", formatCandidates(pt.ContainerCandidates))
	} else if pt.BlockedReason != "" {
		fmt.Fprintf(out, "    bloqueio: %s\n", pt.BlockedReason)
	}
	if len(pt.Descendants) > 0 {
		fmt.Fprintf(out, "    descendentes detectados: %s\n", formatPIDs(pt.Descendants))
	}
	if pt.Warning != "" && !pt.ContainerAmbiguous {
		fmt.Fprintf(out, "    aviso: %s\n", pt.Warning)
	}
}

func newFreeCmd(deps cliDeps) *cobra.Command {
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
			free := deps.findFreePorts(start, flagEnd, flagCount, nil)
			if flagJSON {
				return printJSONTo(cmd.OutOrStdout(), free)
			}
			if len(free) == 0 {
				return fmt.Errorf("nenhuma porta livre encontrada entre %d e %d", start, flagEnd)
			}
			for _, p := range free {
				fmt.Fprintln(cmd.OutOrStdout(), p)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&flagEnd, "end", 65535, "Porta final da busca")
	cmd.Flags().IntVarP(&flagCount, "count", "n", 1, "Quantidade de portas livres para retornar")
	cmd.Flags().BoolVar(&flagJSON, "json", false, "Saída em JSON")
	return cmd
}

func newWaitCmd(deps cliDeps) *cobra.Command {
	var (
		flagUntil   string
		flagTimeout time.Duration
	)
	cmd := &cobra.Command{
		Use:   "wait <porta>",
		Short: "Aguarda até uma porta ficar livre ou em escuta",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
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
			if err := deps.waitForPort(ctx, port, untilFree, 200*time.Millisecond); err != nil {
				return err
			}
			state := "livre"
			if !untilFree {
				state = "em escuta"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Porta %d está %s.\n", port, state)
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

func expandKillOwners(entries []model.PortEntry, enrich func(*model.ProcessInfo)) []model.PortEntry {
	out := make([]model.PortEntry, 0, len(entries))
	for _, e := range entries {
		primary := e
		primary.ExtraPIDs = nil
		out = append(out, primary)
		for _, extraPID := range e.ExtraPIDs {
			if extraPID <= 0 || extraPID == e.Process.PID {
				continue
			}
			extra := e
			extra.ExtraPIDs = nil
			extra.Process = model.ProcessInfo{
				PID: extraPID,
			}
			if enrich != nil {
				enrich(&extra.Process)
			}
			if extra.Process.Name == "" {
				extra.Process.Name = e.Process.Name
			}
			out = append(out, extra)
		}
	}
	return out
}

func dedupeKillTargets(entries []model.PortEntry) []model.PortEntry {
	seen := make(map[string]bool)
	out := make([]model.PortEntry, 0, len(entries))
	for _, e := range entries {
		key := fmt.Sprintf("pid:%d", e.Process.PID)
		if e.Container != nil && !e.ContainerAmbiguous {
			if e.Container.ID != "" {
				key = "container:" + e.Container.Runtime + ":" + e.Container.ID
			} else if e.Container.Name != "" {
				key = "container:" + e.Container.Runtime + ":name:" + e.Container.Name
			}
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

func filterTargetsByPID(targets []model.PortEntry, pids []int) ([]model.PortEntry, error) {
	byPID := make(map[int]model.PortEntry, len(targets))
	for _, t := range targets {
		if t.Process.PID > 0 {
			byPID[t.Process.PID] = t
		}
	}
	seen := make(map[int]bool)
	out := make([]model.PortEntry, 0, len(pids))
	for _, pid := range pids {
		if seen[pid] {
			continue
		}
		t, ok := byPID[pid]
		if !ok {
			return nil, fmt.Errorf("PID %d não está entre os donos encontrados (%s)", pid, formatTargetSummary(targets))
		}
		seen[pid] = true
		out = append(out, t)
	}
	return out, nil
}

func parseSelectionIndices(raw string, count int) (indices []int, cancelled bool, err error) {
	ans := strings.TrimSpace(strings.ToLower(raw))
	if ans == "" || ans == "n" || ans == "nao" || ans == "não" || ans == "no" || ans == "cancelar" {
		return nil, true, nil
	}
	if ans == "todos" || ans == "all" || ans == "*" {
		out := make([]int, count)
		for i := 0; i < count; i++ {
			out[i] = i
		}
		return out, false, nil
	}
	normalized := strings.ReplaceAll(ans, ",", " ")
	fields := strings.Fields(normalized)
	seen := make(map[int]bool, len(fields))
	out := make([]int, 0, len(fields))
	for _, f := range fields {
		idx, convErr := strconv.Atoi(f)
		if convErr != nil || idx < 1 || idx > count {
			return nil, false, fmt.Errorf("seleção inválida %q: informe números entre 1 e %d, ou 'todos'", f, count)
		}
		if seen[idx] {
			continue
		}
		seen[idx] = true
		out = append(out, idx-1)
	}
	return out, false, nil
}

func parsePort(s string) (int, error) {
	p, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("porta inválida: %q (informe um número entre 1 e 65535)", s)
	}
	return p, nil
}

func parseProtoFlag(cmd *cobra.Command, raw string) (model.Protocol, error) {
	if !cmd.Flags().Changed("proto") {
		return "", nil
	}
	return parseProto(raw)
}

func parseProto(s string) (model.Protocol, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "tcp":
		return model.ProtoTCP, nil
	case "udp":
		return model.ProtoUDP, nil
	default:
		return "", fmt.Errorf("protocolo inválido: %q (use tcp ou udp)", s)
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

func formatPIDs(pids []int) string {
	parts := make([]string, len(pids))
	for i, p := range pids {
		parts[i] = strconv.Itoa(p)
	}
	return strings.Join(parts, ", ")
}

func formatCandidates(candidates []*model.ContainerInfo) string {
	parts := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if c.ID != "" {
			parts = append(parts, fmt.Sprintf("%s (%s)", c.Name, c.ID))
		} else {
			parts = append(parts, c.Name)
		}
	}
	return strings.Join(parts, ", ")
}

func formatTargetSummary(targets []model.PortEntry) string {
	parts := make([]string, 0, len(targets))
	for _, t := range targets {
		parts = append(parts, fmt.Sprintf("PID %d (%s)", t.Process.PID, t.DisplayName()))
	}
	return strings.Join(parts, ", ")
}

func emptyDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func printJSONTo(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
