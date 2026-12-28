package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/FelipeSrutkoske/PortHavn/internal/selfupdate"
	"github.com/FelipeSrutkoske/PortHavn/internal/updater"
)

func newUpdateCmd() *cobra.Command {
	return updateCommand(updater.NewClient)
}

func updateCommand(clientFor func(string) *updater.Client) *cobra.Command {
	var (
		flagCheck   bool
		flagForce   bool
		flagYes     bool
		flagRepo    string
		flagVersion string
	)

	cmd := &cobra.Command{
		Use:     "update",
		Args:    cobra.NoArgs,
		Aliases: []string{"self-update", "upgrade"},
		Short:   "Verifica e atualiza o PortHavn para a versão mais recente",
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			out := cmd.OutOrStdout()
			repo := flagRepo
			if repo == "" {
				repo = os.Getenv("PORTHAVN_REPO")
			}
			if repo == "" {
				repo = Repo
			}

			confirm := func(current, latest, dest string) bool {
				if flagYes {
					return true
				}
				fmt.Fprintf(out, "Atualizar porthavn: %s → %s\nDestino: %s\nContinuar? [s/N]: ", current, latest, dest)
				ans, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				switch strings.TrimSpace(strings.ToLower(ans)) {
				case "s", "sim", "y", "yes":
					return true
				}
				return false
			}

			fmt.Fprintf(out, "Consultando releases de %s...\n", repo)
			client := clientFor(repo)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()

			rel, err := client.FetchRelease(ctx, flagVersion)
			if errors.Is(err, updater.ErrNoRelease) && repo == updater.DefaultRepo && flagVersion == "" {
				fmt.Fprintln(out, "Sem release publicada. Consultando o módulo Go oficial.")
				return selfupdate.Run(out, cmd.ErrOrStderr(), flagCheck, flagForce, confirm)
			}
			if err != nil {
				return err
			}

			fmt.Fprintf(out, "Versão atual: %s\nVersão encontrada: %s\n", Version, rel.TagName)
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

			fmt.Fprintf(out, "Pacote: %s\n", archive.Name)
			if !confirm(Version, rel.TagName, exePath) {
				fmt.Fprintln(out, "Cancelado.")
				return nil
			}

			fmt.Fprintf(out, "Baixando %s e verificando SHA-256...\n", archive.Name)
			if err := client.Install(ctx, archive, checksums, exePath); err != nil {
				return err
			}
			fmt.Fprintf(out, "PortHavn atualizado para %s (%s).\n", rel.TagName, exePath)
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
