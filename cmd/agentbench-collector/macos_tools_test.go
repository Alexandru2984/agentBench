package main

import "testing"

func TestMacOSToolOutput(t *testing.T) {
	const top = "Load Avg: 2.10, 2.00, 1.90\nCPU usage: 9.0% user, 9.0% sys, 82.0% idle\n\nProcesses: 400 total\nCPU usage: 5.26% user, 10.52% sys, 84.21% idle\n"
	if cpu, ok := parseTopCPU(top); !ok || cpu < 15.78 || cpu > 15.80 {
		t.Errorf("CPU = %v, %v; want the second report", cpu, ok)
	}
	if _, ok := parseTopCPU("CPU usage: 5.26% user, 10.52% sys, 84.21% idle"); ok {
		t.Error("the average since boot was reported as current CPU")
	}
	if total, load, ok := parseMemoryAndLoad("17179869184\n{ 2.01 1.96 1.90 }\n"); !ok || total != 17179869184 || load != 2.01 {
		t.Errorf("memory and load = %d, %v, %v", total, load, ok)
	}
	const vmStat = `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                               10000.
Pages active:                            300000.
Pages wired down:                        100000.
Pages purgeable:                          10000.
"Translation faults":                 999999999.
File-backed pages:                       150000.
Anonymous pages:                         210000.
Pages occupied by compressor:             50000.
`
	if used, ok := parseVMStat(vmStat); !ok || used != 350000*16384 {
		t.Errorf("used memory = %d, %v", used, ok)
	}
	for _, output := range []string{"", "{ }", "page size of 0 bytes", "Mach (page size of 4096 bytes)\nPages free: 5."} {
		if _, ok := parseVMStat(output); ok {
			t.Errorf("incomplete vm_stat output accepted: %q", output)
		}
		if _, _, ok := parseMemoryAndLoad(output); ok {
			t.Errorf("incomplete sysctl output accepted: %q", output)
		}
	}
}
