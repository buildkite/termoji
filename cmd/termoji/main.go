package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/buildkite/termoji"
)

func main() {
	if err := run(os.Stdout, os.Stdin, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(stdout io.Writer, stdin io.Reader, args []string) error {
	flags := flag.NewFlagSet("termoji", flag.ContinueOnError)
	flags.SetOutput(io.Discard)

	var cacheDir string
	var stream bool
	var termProgram string

	flags.StringVar(&cacheDir, "cache-dir", "", "override the emoji cache directory")
	flags.BoolVar(&stream, "stream", false, "read stdin and render it line by line")
	flags.StringVar(&termProgram, "term-program", "", "override TERM_PROGRAM detection")
	flags.Usage = func() {}

	if err := flags.Parse(args); err != nil {
		return usageError(err)
	}

	renderer, err := termoji.New(termoji.Options{
		CacheDir:    cacheDir,
		TermProgram: termProgram,
	})
	if err != nil {
		return err
	}

	if stream {
		writer := renderer.Writer(stdout)
		if _, err := io.Copy(writer, stdin); err != nil {
			return err
		}
		return writer.Flush()
	}

	if flags.NArg() == 0 {
		return usageError(fmt.Errorf("provide text to render or use -stream"))
	}

	_, err = fmt.Fprintln(stdout, renderer.Render(strings.Join(flags.Args(), " ")))
	return err
}

func usageError(err error) error {
	return fmt.Errorf("%w\nusage: termoji [flags] <text>\n       termoji -stream < input.log\n\nflags:\n  -cache-dir string\n    \toverride the emoji cache directory\n  -stream\n    \tread stdin and render it line by line\n  -term-program string\n    \toverride TERM_PROGRAM detection", err)
}
