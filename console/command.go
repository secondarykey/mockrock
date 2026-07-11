package console

import (
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/xerrors"
)

func (c *Console) Run(cmd string) (bool, error) {

	cmd = strings.Trim(cmd, " \n")
	if cmd == "" && c.mode == CommandMode {
		return false, nil
	}

	var err error
	//switch,quit
	switch cmd {
	case "tran":
		c.mode = TranMode
		return false, c.startTranscription()
	case "quit":
		q := false
		if c.mode == CommandMode {
			q = true
			fmt.Println("bye!")
		} else {
			c.mode = CommandMode
			c.stopTranscription()
		}
		return q, nil
	}

	ok := false
	//command
	switch c.mode {
	case CommandMode:
		ok, err = c.runCommand(cmd)
		if err != nil {
			return false, err
		}
	case TranMode:
		ok, err = c.runTran(cmd)
		if err != nil {
			return false, err
		}
	}

	err = fmt.Errorf("command NotFound[%s]", cmd)
	if ok {
		err = nil
	}

	return false, err
}

func (c *Console) runCommand(cmd string) (bool, error) {

	setter := false
	val := ""
	s := strings.Split(cmd, " ")
	if len(s) == 2 {
		setter = true
		val = strings.Trim(s[1], " \n")
	}

	switch {
	case cmd == "ls":
		c.PrintList()
		return true, nil
	case cmd == "save":
		err := c.Save()
		if err != nil {
			return true, xerrors.Errorf("Save() error: %w", err)
		}
		return true, nil
	case cmd == "rename":
		err := c.Rename()
		if err != nil {
			return true, xerrors.Errorf("Rename() error: %w", err)
		}
		return true, nil
	case cmd == "refresh":
		err := c.Refresh()
		if err != nil {
			return true, xerrors.Errorf("Refresh() error: %w", err)
		}
		return true, nil
	case c.isCommand(cmd, "copy"):
		err := c.Copy(val)
		if err != nil {
			return true, xerrors.Errorf("Copy() error: %w", err)
		}
		return true, nil
	case c.isCommand(cmd, "create"):
		err := c.Create(val)
		if err != nil {
			return true, xerrors.Errorf("Create() error: %w", err)
		}
		return true, nil
	case c.isCommand(cmd, "change"):
		err := c.Change(val)
		if err != nil {
			return true, xerrors.Errorf("Change() error: %w", err)
		}
		return true, nil
	case c.isCommand(cmd, "current"):
		if setter {
			if v, err := strconv.Atoi(val); err == nil {
				c.tranCurrent = v
			}
		}
		fmt.Printf("current = %d\n", c.tranCurrent)
		return true, nil
	case c.isCommand(cmd, "autosave"):
		if setter {
			if v, err := strconv.ParseBool(val); err == nil {
				c.autoSave = v
			}
		}
		fmt.Printf("autosave = %t\n", c.autoSave)
		return true, nil
	case c.isCommand(cmd, "loop"):
		if setter {
			if v, err := strconv.Atoi(val); err == nil {
				c.tranLoop = v
			}
		}
		fmt.Printf("loop = %d\n", c.tranLoop)
		return true, nil
	case c.isCommand(cmd, "continue"):
		if setter {
			if v, err := strconv.ParseBool(val); err == nil {
				c.tranContinue = v
			}
		}
		fmt.Printf("continue = %t\n", c.tranContinue)
		return true, nil
	case cmd == "play":
		err := c.play()
		if err != nil {
			return true, xerrors.Errorf("play() error: %w", err)
		}
		return true, nil
	case cmd == "stop":
		c.stopTranscription()
		return true, nil
	}
	return false, nil
}

func (c *Console) isCommand(cmd string, name string) bool {
	return cmd == name || strings.HasPrefix(cmd, name+" ")
}

func (c *Console) runTran(cmd string) (bool, error) {

	switch cmd {
	case "", "n":
		return true, c.nextTranscription()
	case "p":
		return true, c.prevTranscription()
	case "r":
		return true, c.replay()
	default:
		//値の更新
		return true, c.updateTranscription(cmd)
	}
}

func (c *Console) PrintList() {
	lines := c.listFile.Lines
	for idx, line := range lines {
		fmt.Printf("%4d %-20s %40s\n", idx+1, RuneFormat(line.FileName), RuneFormat(line.Text))
	}
}
