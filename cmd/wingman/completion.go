package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"
)

func completionCommand() *cli.Command {
	return &cli.Command{Name: "completion", Aliases: []string{"completions"}, Usage: "Print a shell completion script", ArgsUsage: "bash|zsh|fish|pwsh", Action: func(_ context.Context, cmd *cli.Command) error {
		if cmd.Args().Len() != 1 {
			return errors.New("usage: wingman completion bash|zsh|fish|pwsh")
		}
		var script string
		switch cmd.Args().First() {
		case "bash":
			script = `_wingman() {
    local word cur="${COMP_WORDS[COMP_CWORD]}"
    COMPREPLY=()
    while IFS= read -r word; do
        [[ $word == "$cur"* ]] && COMPREPLY+=("$word")
    done < <(wingman __complete "${COMP_WORDS[@]:1:COMP_CWORD-1}" 2>/dev/null)
}
complete -o default -F _wingman wingman`
		case "zsh":
			script = `_wingman() {
    local -a candidates
    candidates=("${(@f)$(wingman __complete "${words[@]:1:$((CURRENT-2))}" 2>/dev/null)}")
    compadd -- "${candidates[@]}" || _files
}
compdef _wingman wingman`
		case "fish":
			s, err := cmd.Root().ToFishCompletion()
			if err != nil {
				return err
			}
			script = s
		case "pwsh", "powershell":
			script = `Register-ArgumentCompleter -Native -CommandName wingman -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $prior = @($commandAst.CommandElements | Select-Object -Skip 1 | Where-Object { $_.Extent.EndOffset -le ($cursorPosition - $wordToComplete.Length) } | ForEach-Object { $_.Extent.Text })
    wingman __complete @prior | Where-Object { $_.StartsWith($wordToComplete) }
}`
		default:
			return errors.New("expected bash, zsh, fish, or pwsh")
		}
		_, err := fmt.Fprintln(commandWriter(cmd), script)
		return err
	}}
}

func completionCandidates(_ context.Context, cmd *cli.Command) error {
	node := cmd.Root()
	for _, arg := range cmd.Args().Slice() {
		if arg == "--" {
			return nil
		}
		if next := node.Command(arg); next != nil && !next.Hidden {
			node = next
		}
	}
	out := commandWriter(cmd)
	for _, sub := range node.VisibleCommands() {
		for _, name := range sub.Names() {
			fmt.Fprintln(out, name)
		}
	}
	for _, flag := range node.VisibleFlags() {
		for _, name := range flag.Names() {
			if len(name) == 1 {
				fmt.Fprintln(out, "-"+name)
			} else if !strings.HasPrefix(name, "-") {
				fmt.Fprintln(out, "--"+name)
			}
		}
	}
	return nil
}
