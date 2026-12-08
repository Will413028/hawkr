package main

import (
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "jetgen:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法：jetgen tables|pub -module <模組> -out <目錄> [-use <擁有者>:<pub 函式>]")
	}
	switch args[0] {
	case "tables":
		return runTables(args[1:])
	case "pub":
		return runPub(args[1:])
	default:
		return fmt.Errorf("不認得的子命令 %q（tables 或 pub）", args[0])
	}
}
