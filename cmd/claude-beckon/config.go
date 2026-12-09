package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// editors are tried, in order, when neither $VISUAL nor $EDITOR is set.
var editors = []string{"nano", "vim", "vi", "notepad"}

// runEditor opens path in editor; a variable, so tests use a fake.
var runEditor = func(editor, path string, stdin io.Reader, stdout, stderr io.Writer) error {
	argv := strings.Fields(editor)
	cmd := exec.Command(argv[0], append(argv[1:], path)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	return cmd.Run()
}

func (g *globals) loadConfig() (config.Config, config.Report) {
	return config.Load(config.Options{Env: g.env, Home: g.home, Path: g.configPath})
}

func newConfigCmd(g *globals) *cobra.Command {
	cmd := group("config", "Inspect and edit the configuration")
	cmd.Long = "config manages the TOML configuration. Every key is optional; the defaults\n" +
		"are the behaviour with no file. Precedence, lowest to highest: built-in\n" +
		"defaults, the config file, the environment (CLAUDE_BECKON_*), then flags."
	cmd.AddCommand(
		&cobra.Command{
			Use:   "path",
			Short: "Print where the configuration is read from",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				_, rep := g.loadConfig()
				state := "(exists)"
				if !rep.Exists {
					state = "(not present — using defaults)"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", rep.Path, state)
				return nil
			},
		},
		&cobra.Command{
			Use:   "edit",
			Short: "Open the configuration in $VISUAL or $EDITOR",
			Long: "edit opens the config file in $VISUAL, $EDITOR, or the first common editor\n" +
				"installed. With no file yet it first writes one holding every default.",
			Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error { return g.configEdit(cmd) },
		},
		&cobra.Command{
			Use:   "validate",
			Short: "Report every problem in the configuration",
			Long: "validate reports each problem by file and key. An error is a value this build\n" +
				"cannot honour (the default is used instead) and exits 1; a warning is a key it\n" +
				"does not recognise, which is never fatal.",
			Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				_, rep := g.loadConfig()
				for _, p := range rep.Problems {
					fmt.Fprintln(cmd.ErrOrStderr(), p)
				}
				if rep.Problems.HasErrors() {
					return fmt.Errorf("configuration has %d problem(s)", len(rep.Problems))
				}
				if n := len(rep.Problems); n > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "ok, with %d warning(s)\n", n)
					return nil
				}
				fmt.Fprintln(cmd.OutOrStdout(), "ok")
				return nil
			},
		},
		&cobra.Command{
			Use:   "dump",
			Short: "Print the resolved configuration as TOML",
			Long:  "dump prints every key at its effective value, after the whole precedence chain.",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				c, _ := g.loadConfig()
				_, err := cmd.OutOrStdout().Write(config.Dump(c))
				return err
			},
		},
	)
	return cmd
}

func (g *globals) configEdit(cmd *cobra.Command) error {
	path := paths.ConfigFile(g.env, g.home, g.configPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	// O_EXCL: if a file appeared since we looked, it is the user's.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	switch {
	case err == nil:
		_, werr := io.WriteString(f, config.Starter)
		if err := errors.Join(werr, f.Close()); err != nil {
			return fmt.Errorf("write starter config: %w", err)
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "created %s\n", path)
	case !errors.Is(err, fs.ErrExist):
		return fmt.Errorf("create config: %w", err)
	}

	editor := ""
	for _, key := range []string{"VISUAL", "EDITOR"} {
		if v, ok := paths.Lookup(g.env, key); ok && strings.TrimSpace(v) != "" {
			editor = v
			break
		}
	}
	if editor == "" {
		for _, e := range editors {
			if _, err := exec.LookPath(e); err == nil {
				editor = e
				break
			}
		}
	}
	if editor == "" {
		return errors.New("no editor found: set $VISUAL or $EDITOR")
	}
	return runEditor(editor, path, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
}
