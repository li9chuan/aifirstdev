package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"time"

	"github.com/li9chuan/aifirstdev/aifd-tools/internal/luban"
	"github.com/li9chuan/aifirstdev/aifd-tools/internal/toolchain"
)

func configCmd(args []string, stdout, stderr io.Writer, cwd string) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		configUsage(stdout)
		return 0
	}
	var o luban.Options
	var variants, expected, extra multiFlag
	var diagnostics bytes.Buffer
	o.Command = args[0]
	fs := newFlagSet("config "+o.Command, &diagnostics)
	fs.StringVar(&o.Project, "project", "", "project root")
	fs.StringVar(&o.Conf, "conf", "", "Luban configuration")
	fs.StringVar(&o.Target, "target", "", "target from luban.conf")
	fs.StringVar(&o.Format, "format", "", "go-bin")
	fs.StringVar(&o.Out, "out", "", "new candidate directory")
	fs.Var(&variants, "variant", "default or full table name = variant (repeatable)")
	fs.Var(&expected, "expect-table", "full table name = expected variant (repeatable)")
	fs.Var(&extra, "x", "path or localization option (repeatable)")
	asJSON := fs.Bool("json", false, "write one structured result")
	timeout := fs.Duration("timeout", 5*time.Minute, "whole task timeout")
	err := fs.Parse(args[1:])
	if errors.Is(err, flag.ErrHelp) {
		configUsage(stdout)
		fs.SetOutput(stdout)
		fs.PrintDefaults()
		return 0
	}
	if err != nil || fs.NArg() != 0 || *timeout <= 0 {
		if err == nil {
			err = errors.New("unexpected arguments or non-positive timeout")
		}
		return printConfigResult(stdout, stderr, *asJSON || slices.Contains(args, "--json"), luban.Usage(o.Command, err.Error()))
	}
	if o.Project == "" {
		o.Project = findProjectRoot(cwd)
	}
	if o.Project, err = filepath.Abs(o.Project); err != nil {
		return printConfigResult(stdout, stderr, *asJSON, luban.Usage(o.Command, err.Error()))
	}
	o.Tools = toolchain.ProjectToolVersionDir(o.Project, "", "", toolchain.ToolLuban, luban.Version)
	o.Variants, o.Expected, o.Extra = variants, expected, extra
	interrupt, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(interrupt, *timeout)
	defer cancel()
	return printConfigResult(stdout, stderr, *asJSON, luban.Run(ctx, o))
}

func printConfigResult(stdout, stderr io.Writer, asJSON bool, r luban.Result) int {
	if asJSON {
		if err := json.NewEncoder(stdout).Encode(r); err != nil {
			fmt.Fprintln(stderr, err)
			return 4
		}
	} else if !r.OK {
		for _, message := range r.Errors {
			fmt.Fprintf(stderr, "config %s (%s): %s\n", r.Command, r.Stage, message)
		}
	} else {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(r.Result); err != nil {
			fmt.Fprintln(stderr, err)
			return 4
		}
	}
	return r.ExitCode
}
