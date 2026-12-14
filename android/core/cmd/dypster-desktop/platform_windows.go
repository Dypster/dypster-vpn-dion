//go:build windows

package main

import (
	"os"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

const taskName = "Dypster VPN"

func isAdmin() bool {
	var sid *windows.SID
	if err := windows.AllocateAndInitializeSid(&windows.SECURITY_NT_AUTHORITY, 2, windows.SECURITY_BUILTIN_DOMAIN_RID,
		windows.DOMAIN_ALIAS_RID_ADMINS, 0, 0, 0, 0, 0, 0, &sid); err != nil {
		return false
	}
	defer windows.FreeSid(sid)
	member, err := windows.Token(0).IsMember(sid)
	return err == nil && member && windows.GetCurrentProcessToken().IsElevated()
}

// relaunchElevated перезапускает приложение с правами администратора (окно UAC).
func relaunchElevated(args string) error {
	exe, _ := os.Executable()
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	params, _ := windows.UTF16PtrFromString(args)
	return windows.ShellExecute(0, verb, file, params, nil, windows.SW_NORMAL)
}

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd
}

// setAutostart — задача планировщика при входе в систему (с наивысшими правами,
// чтобы режим «весь компьютер» запускался без окна UAC).
func setAutostart(on bool) error {
	if !on {
		out, err := hidden(exec.Command("schtasks", "/Delete", "/TN", taskName, "/F")).CombinedOutput()
		if err != nil && !strings.Contains(string(out), "не удается") && !strings.Contains(strings.ToLower(string(out)), "cannot find") {
			return err
		}
		return nil
	}
	exe, _ := os.Executable()
	rl := "LIMITED"
	if isAdmin() {
		rl = "HIGHEST"
	}
	return hidden(exec.Command("schtasks", "/Create", "/TN", taskName, "/SC", "ONLOGON", "/RL", rl, "/F",
		"/TR", `"`+exe+`" --autostart`)).Run()
}

var (
	kernel32    = windows.NewLazySystemDLL("kernel32.dll")
	createMutex = kernel32.NewProc("CreateMutexW")
)

// singleInstance — false, если приложение уже запущено.
func singleInstance() bool {
	name, _ := windows.UTF16PtrFromString("Local\\DypsterVPN")
	h, _, err := createMutex.Call(0, 0, uintptr(unsafePointer(name)))
	return h != 0 && err != windows.ERROR_ALREADY_EXISTS
}
