package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"havn/internal/updater"
)

func newUpdateCmd() *cobra.Command {
	var (
		flagCheck   bool
		flagForce   bool
		flagYes     bool
		flagRepo    string
		flagVersion string
	)

	cmd := &cobra.Command{
		Use:     "update",
		Aliases: []string{"self-update", "upgrade"},
		Short:   "Verifica e atualiza o Havn para a versão mais recente",
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			out := cmd.OutOrStdout()
			repo := flagRepo
			if repo == "" {
				repo = os.Getenv("HAVN_REPO")
			}
			if repo == "" {
				repo = Repo
			}

			client := updater.NewClient(repo)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()

			rel, err := client.FetchRelease(ctx, flagVersion)
			if err != nil {
				return err
			}

			cmp := updater.CompareVersions(Version, rel.TagName)
			if cmp >= 0 && !flagForce && flagVersion == "" {
				fmt.Fprintf(out, "Você já está na versão mais recente (%s).\n", Version)
				return nil
			}

			if flagCheck {
				if cmp < 0 {
					fmt.Fprintf(out, "Nova versão disponível: %s → %s\n", Version, rel.TagName)
					if rel.HTMLURL != "" {
						fmt.Fprintf(out, "Notas: %s\n", rel.HTMLURL)
					}
					return nil
				}
				fmt.Fprintf(out, "Versão atual (%s) está atualizada (última: %s).\n", Version, rel.TagName)
				return nil
			}

			archive, checksums, err := client.FindAsset(rel)
			if err != nil {
				return err
			}

			exePath, err := os.Executable()
			if err != nil {
				return fmt.Errorf("não foi possível localizar o binário atual: %w", err)
			}
			if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
				exePath = resolved
			}

			if !flagYes {
				fmt.Fprintf(out, "Atualizar havn: %s → %s\n", Version, rel.TagName)
				fmt.Fprintf(out, "Destino: %s\n", exePath)
				fmt.Fprintf(out, "Asset:   %s\n", archive.Name)
				fmt.Fprint(out, "Continuar? [s/N]: ")
				reader := bufio.NewReader(cmd.InOrStdin())
				ans, _ := reader.ReadString('\n')
				ans = strings.TrimSpace(strings.ToLower(ans))
				if ans != "s" && ans != "sim" && ans != "y" && ans != "yes" {
					fmt.Fprintln(out, "Cancelado.")
					return nil
				}
			}

			fmt.Fprintf(out, "Baixando %s...\n", archive.Name)
			if err := client.Install(ctx, archive, checksums, exePath); err != nil {
				return err
			}
			fmt.Fprintf(out, "Havn atualizado para %s (%s).\n", rel.TagName, exePath)
			return nil
		},
	}

	cmd.Flags().BoolVar(&flagCheck, "check", false, "Apenas verifica se há atualização disponível")
	cmd.Flags().BoolVar(&flagForce, "force", false, "Reinstala mesmo se já estiver na mesma versão")
	cmd.Flags().BoolVarP(&flagYes, "yes", "y", false, "Não pedir confirmação")
	cmd.Flags().StringVar(&flagRepo, "repo", "", "Repositório GitHub (owner/repo)")
	cmd.Flags().StringVar(&flagVersion, "version", "", "Instalar uma versão específica (ex: v0.2.0)")
	return cmd
}
