//go:build !urfave_cli_no_completion

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompletionCommandSetup(t *testing.T) {
	tests := []struct {
		name string
		cmd  *Command
		want []string
	}{
		{
			name: "EnableShellCompletion",
			cmd:  &Command{EnableShellCompletion: true},
			want: []string{"sub", "help h", "completion", "--help -h"},
		},
		{
			name: "ShellCompletionCommandName",
			cmd:  &Command{EnableShellCompletion: true, ShellCompletionCommandName: "complete"},
			want: []string{"sub", "help h", "complete", "--help -h"},
		},
		{
			name: "ConfigureShellCompletionCommand",
			cmd:  &Command{ConfigureShellCompletionCommand: func(cmd *Command) { cmd.Aliases = []string{"comp"} }},
			want: []string{"sub", "help h", "completion comp", "--help -h"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Only the root command gets a completion command.
			sub := &Command{Name: "sub", EnableShellCompletion: true, Action: noop}
			tt.cmd.Commands = []*Command{sub}
			mustRun(t, tt.cmd, "sub")

			assert.Equal(t, tt.want, commandAndFlagNames(tt.cmd))
			assert.Equal(t, []string{"help h", "--help -h"}, commandAndFlagNames(sub))
		})
	}
}

func TestCompletionCommandHelp(t *testing.T) {
	const completionHelp = `NAME:
   app completion - Output shell completion script for bash, zsh, fish, or Powershell

USAGE:
   app completion [command [command options]]

DESCRIPTION:
   Output shell completion script for bash, zsh, fish, or Powershell.
   Source the output to enable completion.

   # .bashrc
   source <(app completion bash)

   # .zshrc
   source <(app completion zsh)

   # fish
   app completion fish > ~/.config/fish/completions/app.fish

   # Powershell
   Output the script to path/to/autocomplete/app.ps1 and run it.


COMMANDS:
   bash  Output bash completion script
   zsh   Output zsh completion script
   fish  Output fish completion script
   pwsh  Output pwsh completion script

OPTIONS:
   --help, -h  show help
`
	const bashHelp = `NAME:
   app completion bash - Output bash completion script

USAGE:
   app completion bash [options]

OPTIONS:
   --help, -h  show help
`

	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "no shell", args: []string{"completion"}, want: completionHelp},
		{name: "short help flag", args: []string{"completion", "-h"}, want: completionHelp},
		{name: "long help flag", args: []string{"completion", "--help"}, want: completionHelp},
		{name: "short help flag after a shell", args: []string{"completion", "bash", "-h"}, want: bashHelp},
		{name: "long help flag after a shell", args: []string{"completion", "bash", "--help"}, want: bashHelp},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{
				EnableShellCompletion: true,
				// The completion command does not ask for it.
				Flags: []Flag{&StringFlag{Name: "token", Required: true}},
			}
			assert.Equal(t, tt.want, mustRun(t, cmd, tt.args...))
		})
	}
}

func TestCompletionCommandRenamed(t *testing.T) {
	cmd := &Command{EnableShellCompletion: true, ShellCompletionCommandName: "shell-setup"}
	out := mustRun(t, cmd, "shell-setup")

	// The setup instructions use the new name too.
	assert.Contains(t, out, "source <(app shell-setup bash)")
	assert.Contains(t, out, "app shell-setup fish > ~/.config/fish/completions/app.fish")
	assert.NotContains(t, out, "app completion")
}

func TestCompletionCommandUnknown(t *testing.T) {
	t.Run("completion is disabled", func(t *testing.T) {
		codes := captureExit(t)
		_, err := run(t, &Command{}, "completion")
		assert.EqualError(t, err, "No help topic for 'completion'")
		assert.Equal(t, []int{3}, *codes)
	})

	t.Run("unknown shell", func(t *testing.T) {
		codes := captureExit(t)
		_, err := run(t, &Command{EnableShellCompletion: true}, "completion", "tcsh")
		assert.EqualError(t, err, "No help topic for 'tcsh'")
		assert.Equal(t, []int{3}, *codes)
	})
}

func TestCompletionCommandErrors(t *testing.T) {
	t.Run("the script cannot be written", func(t *testing.T) {
		codes := captureExit(t)
		r, w := io.Pipe()
		require.NoError(t, r.CloseWithError(errors.New("disk full")))

		cmd := &Command{EnableShellCompletion: true, Writer: w}
		err := cmd.Run(t.Context(), []string{"app", "completion", "bash"})
		assert.EqualError(t, err, "disk full")
		assert.Equal(t, []int{1}, *codes)
	})
}

func TestCompletionConfiguredCommand(t *testing.T) {
	cmd := &Command{
		// The configured command prints a script that asks for completions, so
		// they work without EnableShellCompletion.
		ConfigureShellCompletionCommand: func(cmd *Command) { cmd.Hidden = false },
		HideHelpCommand:                 true,
		Commands:                        []*Command{{Name: "hello", Usage: "say hello", Action: failAction}},
	}

	assert.Equal(t,
		"hello:say hello\ncompletion:Output shell completion script for bash, zsh, fish, or Powershell\n",
		mustRun(t, cmd, completionFlag))
	assert.Empty(t, mustRun(t, cmd, "hello", completionFlag))
}

// The command prints a script for the program, wherever it is in the graph.
func TestCompletionConfiguredSubcommand(t *testing.T) {
	cmd := &Command{
		EnableShellCompletion: true,
		Commands: []*Command{{
			Name:                            "sub",
			ConfigureShellCompletionCommand: func(cmd *Command) { cmd.Usage = "configured" },
		}},
	}
	assert.Contains(t, mustRun(t, cmd, "sub", "completion", "bash"), "-F __app_bash_autocomplete app")
	assert.Equal(t, "configured", cmd.Command("sub").Command("completion").Usage)
}

// PrefixMatchCommands counts a hidden command only if no visible one matches.
func TestCompletionCommandPrefixMatch(t *testing.T) {
	newCommand := func() *Command {
		return &Command{
			PrefixMatchCommands:   true,
			EnableShellCompletion: true,
			Commands:              []*Command{{Name: "commit", Action: printArgs}},
		}
	}
	assert.Equal(t, `app commit ["x"]`, mustRun(t, newCommand(), "com", "x"))

	captureExit(t)
	cmd := newCommand()
	cmd.ConfigureShellCompletionCommand = func(cmd *Command) { cmd.Hidden = false }
	_, err := run(t, cmd, "com", "x")
	assert.EqualError(t, err, `Command "com" is ambiguous: it matches commit, completion`)
}

// A shell runs the completion command when it starts, with stdin connected to
// the terminal, so reading arguments from it would block the shell.
func TestCompletionCommandReadArgsFromStdin(t *testing.T) {
	stdin := strings.NewReader("typed later\n")
	out := mustRun(t, &Command{
		EnableShellCompletion: true,
		ReadArgsFromStdin:     true,
		Reader:                stdin,
		Action:                failAction,
	}, "completion", "bash")
	assert.Contains(t, out, "complete -o bashdefault")
	assert.Equal(t, int(stdin.Size()), stdin.Len(), "stdin was read")
}

func TestCompletionCommandPrefixSkipsStdin(t *testing.T) {
	stdin := strings.NewReader("typed later\n")
	cmd := &Command{
		EnableShellCompletion: true,
		PrefixMatchCommands:   true,
		ReadArgsFromStdin:     true,
		Reader:                stdin,
		Commands:              []*Command{{Name: "commit", Action: printArgs}},
	}

	assert.Contains(t, mustRun(t, cmd, "compl", "bash"), "complete -o bashdefault")
	assert.Equal(t, int(stdin.Size()), stdin.Len(), "stdin was read")

	// The visible command wins over the hidden completion command.
	assert.Equal(t, `app commit ["typed" "later"]`, mustRun(t, cmd, "com"))
}

// The parser finds the completion command, so stdin is not read wherever the
// command line has it, and only then.
func TestCompletionCommandSkipsStdin(t *testing.T) {
	zero := 0
	tests := []struct {
		name  string
		setup func(*Command)
		args  []string
		reads bool
	}{
		{name: "without a shell", args: []string{"completion"}},
		{name: "after a flag", args: []string{"--debug", "completion", "bash"}},
		{name: "after the value of a flag", args: []string{"--name", "x", "completion", "bash"}},
		{name: "without a shell after a flag", args: []string{"--debug", "completion"}},
		{name: "after a double dash", args: []string{"--", "completion", "bash"}},
		{
			name:  "after a double dash with a default command",
			setup: func(cmd *Command) { cmd.DefaultCommand = "commit" },
			args:  []string{"--", "completion", "bash"},
		},
		{
			name:  "abbreviation after a flag",
			setup: func(cmd *Command) { cmd.PrefixMatchCommands = true },
			args:  []string{"--debug", "compl", "bash"},
		},
		{
			name:  "without flag parsing",
			setup: func(cmd *Command) { cmd.SkipFlagParsing = true },
			args:  []string{"completion", "bash"},
		},
		{
			name:  "with StopOnNthArg",
			setup: func(cmd *Command) { cmd.StopOnNthArg = &zero },
			args:  []string{"completion", "bash"},
		},
		{name: "value of a flag", args: []string{"--name", "completion"}, reads: true},
		{name: "second argument", args: []string{"commit", "completion"}, reads: true},
		{name: "after an empty argument", args: []string{"", "completion"}, reads: true},
		{name: "after the help flag", args: []string{"--help", "completion"}, reads: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdin := strings.NewReader("typed later\n")
			cmd := &Command{
				EnableShellCompletion: true,
				ReadArgsFromStdin:     true,
				Reader:                stdin,
				Flags:                 []Flag{&BoolFlag{Name: "debug"}, &StringFlag{Name: "name"}},
				Commands:              []*Command{{Name: "commit", Action: printArgs}},
				Action:                printArgs,
			}
			if tt.setup != nil {
				tt.setup(cmd)
			}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.reads, stdin.Len() == 0, "whether stdin was read")
		})
	}
}

// A custom matcher can select the completion command too. It sees the argument
// only once.
func TestCompletionCommandSuggestCommandFuncSkipsStdin(t *testing.T) {
	for _, prefixMatch := range []bool{false, true} {
		t.Run(fmt.Sprintf("PrefixMatchCommands=%t", prefixMatch), func(t *testing.T) {
			var asked []string
			stdin := strings.NewReader("typed later\n")
			out := mustRun(t, &Command{
				EnableShellCompletion: true,
				PrefixMatchCommands:   prefixMatch,
				ReadArgsFromStdin:     true,
				Reader:                stdin,
				SuggestCommandFunc: func(commands []*Command, name string) string {
					asked = append(asked, name)
					return SuggestCommand(commands, name)
				},
			}, "compl", "bash")
			assert.Contains(t, out, "complete -o bashdefault")
			assert.Equal(t, int(stdin.Size()), stdin.Len(), "stdin was read")
			assert.Equal(t, []string{"compl"}, asked)
		})
	}
}

// A validator for the arguments of the app must not reject the name of the
// shell, or "source <(app completion bash)" loads nothing.
func TestCompletionCommandSkipsArgValidator(t *testing.T) {
	out := mustRun(t, &Command{
		EnableShellCompletion: true,
		ArgValidator:          func(context.Context, *Command) error { return errors.New("expected one file") },
		Action:                failAction,
	}, "completion", "bash")
	assert.Contains(t, out, "complete -o bashdefault")
}
