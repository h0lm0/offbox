// offbox-net-helper is the small root helper installed by `offbox setup`.
package main

import (
	"fmt"
	"os"

	"github.com/ncnlvp/offbox/internal/egress"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: offbox-net-helper <set NAME | del NAME | sync | status>")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "set":
		if len(os.Args) != 3 {
			err = fmt.Errorf("usage: offbox-net-helper set <name>")
		} else {
			err = egress.CmdSet(os.Args[2], os.Stdin)
		}
	case "del":
		if len(os.Args) != 3 {
			err = fmt.Errorf("usage: offbox-net-helper del <name>")
		} else {
			err = egress.CmdDel(os.Args[2])
		}
	case "sync":
		err = egress.CmdSync()
	case "status":
		err = egress.CmdStatus()
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "offbox-net-helper: %v\n", err)
		os.Exit(1)
	}
}
