package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Proxima101n/yum"
)

func main() {
	showVersion := flag.Bool("version", false, "print the version")
	replFlag := flag.Bool("repl", false, "start the REPL even when input is piped")
	flag.BoolVar(showVersion, "v", false, "print the version")
	flag.Usage = usage
	flag.Parse()

	if *showVersion {
		fmt.Println("yum " + yum.Version)
		return
	}

	reader := bufio.NewReader(os.Stdin)
	ask := func(prompt string) string {
		fmt.Print(prompt)
		line, _ := reader.ReadString('\n')
		return strings.TrimRight(line, "\r\n")
	}

	args := flag.Args()
	if len(args) == 0 {
		if *replFlag || (func() bool {
			stat, err := os.Stdin.Stat()
			return err == nil && (stat.Mode()&os.ModeCharDevice) != 0
		})() {
			repl(reader, ask)
			return
		}
		printResult(yum.RunWithIO(readStdin(), nil))
		return
	}

	failed := false
	for _, path := range args {
		var src []byte
		var err error
		if path == "-" {
			src, err = io.ReadAll(os.Stdin)
		} else {
			src, err = os.ReadFile(path)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "yum: %v\n", err)
			failed = true
			continue
		}
		if !runSource(path, string(src), ask) {
			failed = true
		}
	}

	if failed {
		os.Exit(1)
	}
}

func readStdin() string {
	src, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "yum: %v\n", err)
		os.Exit(1)
	}
	return string(src)
}

func runSource(name, src string, ask ...func(string) string) bool {
	var input func(string) string
	if len(ask) > 0 {
		input = ask[0]
	}

	res := yum.RunWithIO(src, input)
	if res.Output != "" {
		fmt.Println(res.Output)
	}
	for _, d := range res.Errors {
		if d.Line > 0 {
			if d.Col > 1 {
				fmt.Fprintf(os.Stderr, "%s:%d:%d: %s\n", name, d.Line, d.Col, d.Msg)
			} else {
				fmt.Fprintf(os.Stderr, "%s:%d: %s\n", name, d.Line, d.Msg)
			}
		} else {
			fmt.Fprintf(os.Stderr, "%s: %s\n", name, d.Msg)
		}
	}
	return len(res.Errors) == 0
}

func printResult(res yum.Result) {
	if res.Output != "" {
		fmt.Println(res.Output)
	}
	for _, d := range res.Errors {
		if d.Line > 0 {
			fmt.Fprintf(os.Stderr, "line %d: %s\n", d.Line, d.Msg)
		} else {
			fmt.Fprintln(os.Stderr, d.Msg)
		}
	}
}

func repl(reader *bufio.Reader, ask func(string) string) {
	session := yum.NewSession(ask)

	fmt.Printf("Yum %s — :help for commands, :quit to leave\n", yum.Version)

	for {
		fmt.Print("yum> ")
		line, err := reader.ReadString('\n')
		if err != nil {
			fmt.Println()
			return
		}
		t := strings.TrimRight(line, "\r\n")
		trimmed := strings.TrimSpace(t)

		switch trimmed {
		case "":
			continue
		case ":quit", ":exit":
			return
		case ":help":
			fmt.Println(`Enter a statement and press Return.
A line ending in : reads bulleted lines until a blank line.
:reset  clear variables and functions
:quit   leave`)
			continue
		case ":reset":
			session = yum.NewSession(ask)
			fmt.Println("reset")
			continue
		}

		src := t + "\n"

		// A block opener keeps reading until a blank line.
		if strings.HasSuffix(trimmed, ":") {
			for {
				fmt.Print("...   ")
				next, err := reader.ReadString('\n')
				if err != nil {
					break
				}
				if strings.TrimSpace(next) == "" {
					break
				}
				src += next
			}
		}

		printResult(session.Run(src))
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `yum %s — a language that reads like English

usage:
  yum                          start the REPL
  yum --repl < script          REPL with piped input
  yum file.yum [more.yum ...]  run files
  yum - < file.yum             run from stdin
  yum --version                print the version

End statements with ., separate with , and nest with •.
Full reference: LANGUAGE.md
`, yum.Version)
}
