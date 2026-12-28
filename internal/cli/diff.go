package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/FelipeSrutkoske/PortHavn/internal/ports"
)

func resolveBaselineContext(flagProject, flagFile string) (project, projectPath, path string) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	absCwd, err := filepath.Abs(cwd)
	if err != nil {
		absCwd = cwd
	}
	project = strings.TrimSpace(flagProject)
	if project == "" {
		project = filepath.Base(absCwd)
		projectPath = absCwd
	}
	key := absCwd
	if strings.TrimSpace(flagProject) != "" {
		key = "project:" + project
	}
	path = strings.TrimSpace(flagFile)
	if path == "" {
		path = ports.BaselinePath(key)
	}
	return project, projectPath, path
}

func newDiffCmd(deps cliDeps) *cobra.Command {
	var (
		flagProject string
		flagFile    string
		flagJSON    bool
	)

	cmd := &cobra.Command{
		Use:   "diff",
		Short: "Compara a varredura atual com a referência local de portas salva para o projeto",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			_, _, path := resolveBaselineContext(flagProject, flagFile)
			base, err := ports.LoadBaselineFrom(path)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			snap, err := deps.newScanner().Scan(ctx)
			if err != nil {
				return err
			}
			diff := ports.DiffBaseline(base, snap.Entries, time.Now())
			if flagJSON {
				return printJSONTo(cmd.OutOrStdout(), diff)
			}
			printBaselineDiff(cmd.OutOrStdout(), diff)
			return nil
		},
	}

	saveCmd := &cobra.Command{
		Use:   "save",
		Short: "Salva a varredura atual como referência local do projeto",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			project, projectPath, path := resolveBaselineContext(flagProject, flagFile)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			snap, err := deps.newScanner().Scan(ctx)
			if err != nil {
				return err
			}
			base := ports.BuildBaseline(project, projectPath, snap.Entries, time.Now())
			if err := ports.SaveBaselineTo(path, base); err != nil {
				return err
			}
			if flagJSON {
				return printJSONTo(cmd.OutOrStdout(), base)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Referência salva para %q (%d porta(s)) em %s\n",
				base.Project, len(base.Entries), path)
			return nil
		},
	}

	showCmd := &cobra.Command{
		Use:   "show",
		Short: "Exibe a referência local salva para o projeto",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			_, _, path := resolveBaselineContext(flagProject, flagFile)
			base, err := ports.LoadBaselineFrom(path)
			if err != nil {
				return err
			}
			if flagJSON {
				return printJSONTo(cmd.OutOrStdout(), base)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Referência: %s (salva em %s, %d porta(s))\n",
				base.Project, base.SavedAt.Format(time.RFC3339), len(base.Entries))
			for _, e := range base.Entries {
				fmt.Fprintf(cmd.OutOrStdout(), "  %d/%s  [%s]  %s  %s\n",
					e.Port, strings.ToUpper(string(e.Protocol)), e.Exposure, strings.Join(e.Addresses, ","), baselineLabel(e))
			}
			return nil
		},
	}

	deleteCmd := &cobra.Command{
		Use:   "delete",
		Short: "Remove a referência local salva para o projeto",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			_, _, path := resolveBaselineContext(flagProject, flagFile)
			if err := ports.DeleteBaseline(path); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Referência removida: %s\n", path)
			return nil
		},
	}

	cmd.PersistentFlags().StringVar(&flagProject, "project", "", "Nome/identificador do projeto (padrão: diretório atual)")
	cmd.PersistentFlags().StringVar(&flagFile, "file", "", "Caminho explícito para o arquivo de referência")
	cmd.PersistentFlags().BoolVar(&flagJSON, "json", false, "Saída em JSON")
	cmd.AddCommand(saveCmd, showCmd, deleteCmd)
	return cmd
}

func printBaselineDiff(out io.Writer, diff ports.BaselineDiff) {
	fmt.Fprintf(out, "Comparação de portas: %s (base: %s)\n", diff.Project, diff.SavedAt.Format(time.RFC3339))
	if !diff.HasChanges {
		fmt.Fprintf(out, "Nenhuma alteração detectada (%d porta(s) inalterada(s)).\n", diff.Unchanged)
		return
	}

	if len(diff.ExposureChanges) > 0 {
		fmt.Fprintln(out, "\nALTERAÇÕES DE ESCUTA:")
		for _, ch := range diff.ExposureChanges {
			label := ch.Service
			if label == "" {
				label = ch.ContainerName
			}
			if label == "" {
				label = ch.ProcessName
			}
			if label == "" {
				label = "-"
			}
			note := ""
			if ch.LocalToAll {
				note = " [ATENÇÃO: local -> todas as interfaces]"
			} else if ch.Escalated {
				note = " [ATENÇÃO: exposição ampliada]"
			}
			fmt.Fprintf(out, "  ~ %d/%s  %s (%s) -> %s (%s)  %s%s\n",
				ch.Port, strings.ToUpper(string(ch.Protocol)),
				ch.BeforeExposure, strings.Join(ch.BeforeAddresses, ","),
				ch.AfterExposure, strings.Join(ch.AfterAddresses, ","),
				label, note)
		}
	}

	if len(diff.Added) > 0 {
		fmt.Fprintln(out, "\nNOVAS:")
		for _, e := range diff.Added {
			fmt.Fprintf(out, "  + %d/%s  [%s]  %s  %s\n",
				e.Port, strings.ToUpper(string(e.Protocol)), e.Exposure, strings.Join(e.Addresses, ","), baselineLabel(e))
		}
	}

	if len(diff.Removed) > 0 {
		fmt.Fprintln(out, "\nAUSENTES:")
		for _, e := range diff.Removed {
			fmt.Fprintf(out, "  - %d/%s  [%s]  %s  %s\n",
				e.Port, strings.ToUpper(string(e.Protocol)), e.Exposure, strings.Join(e.Addresses, ","), baselineLabel(e))
		}
	}

	fmt.Fprintf(out, "\nInalteradas: %d\n", diff.Unchanged)
}

func baselineLabel(e ports.BaselineEntry) string {
	if e.ContainerName != "" {
		if e.Service != "" {
			return e.ContainerName + " · " + e.Service
		}
		return e.ContainerName
	}
	if e.Service != "" {
		return e.Service
	}
	if e.ProcessName != "" {
		return e.ProcessName
	}
	return "-"
}
