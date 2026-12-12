package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/eyupio/reet.sh/internal/scan"
)

func runSkillRecovery(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("recover-skill", flag.ContinueOnError)
	fs.SetOutput(out)
	copy := fs.String("file", "", "Downloaded skill recovery file")
	to := fs.String("to", "", "Absolute path to a new folder on this computer")
	confirm := fs.String("confirm", "", "Confirmation code printed by the preview")
	fs.Usage = func() {
		fmt.Fprintln(out, "Usage: reet recover-skill --file COPY --to NEW-FOLDER [--confirm CODE]")
		fmt.Fprintln(out, "Without --confirm, previews the files without writing anything.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	if *copy == "" || *to == "" || fs.NArg() != 0 {
		return errors.New("give --file and --to; see reet recover-skill --help")
	}
	c, err := scan.OpenSkillRecovery(*copy)
	if err != nil {
		return err
	}
	return scan.RecoverSkill(c, *to, *confirm, out)
}
