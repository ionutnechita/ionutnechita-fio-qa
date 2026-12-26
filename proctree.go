package main

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// process identifies a running process: the start time tells it apart from
// a later process that got the same ID.
type process struct {
	pid   int
	start string
}

// readProcStat returns the parent and the start time of pid from
// /proc/<pid>/stat.
func readProcStat(pid int) (ppid int, start string, ok bool) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, "", false
	}
	// The command name, in parentheses, may itself hold spaces and
	// parentheses; the fields are counted from its last ")". After it
	// come the state, the parent (field 4 of the line) and, as field 22,
	// the start time.
	stat := string(data)
	end := strings.LastIndexByte(stat, ')')
	if end < 0 {
		return 0, "", false
	}
	fields := strings.Fields(stat[end+1:])
	if len(fields) < 20 {
		return 0, "", false
	}
	ppid, err = strconv.Atoi(fields[1])
	if err != nil {
		return 0, "", false
	}
	return ppid, fields[19], true
}

// descendants returns the processes started, directly or not, by root that
// are running now. Without a readable /proc it returns none.
func descendants(root int) []process {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	children := make(map[int][]process)
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		if ppid, start, ok := readProcStat(pid); ok {
			children[ppid] = append(children[ppid], process{pid, start})
		}
	}
	var found []process
	seen := map[int]bool{root: true}
	queue := []int{root}
	for len(queue) > 0 {
		for _, child := range children[queue[0]] {
			if !seen[child.pid] {
				seen[child.pid] = true
				found = append(found, child)
				queue = append(queue, child.pid)
			}
		}
		queue = queue[1:]
	}
	return found
}

// killProcesses kills those of procs that are still the processes they were
// when they were listed.
func killProcesses(procs []process) {
	for _, p := range procs {
		if _, start, ok := readProcStat(p.pid); ok && start == p.start {
			_ = syscall.Kill(p.pid, syscall.SIGKILL)
		}
	}
}
