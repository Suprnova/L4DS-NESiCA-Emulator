//go:build windows

// Command srcds-stub stands in for srcds.exe, which the arcade install lacks: it loads
// bin\dedicated.dll from a server tree and calls its DedicatedMain entry point with the arguments
// it was given, so the arcade build runs as a dedicated server.
//
// It must be built as a 32-bit console program:
//
//	GOOS=windows GOARCH=386 go build ./cmd/srcds-stub
//
// With -console, dedicated.dll calls AllocConsole and exits when it fails, which it does in a
// process that already has a console. The stub runs in the console its starter gives it instead,
// such as the pool's pseudoconsole, which has no window, and turns dedicated.dll's AllocConsole and
// FreeConsole into calls that do nothing, so the server keeps that console. l4ds-tree builds it
// into each server tree.
//
// The tree is the L4DS_DIR environment variable.
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func main() {
	treeDir := os.Getenv("L4DS_DIR")
	if treeDir == "" {
		panic("L4DS_DIR is not set")
	}
	binDir := filepath.Join(treeDir, "bin")
	if err := os.Chdir(treeDir); err != nil {
		panic(err)
	}
	os.Setenv("PATH", binDir+";"+os.Getenv("PATH"))

	if err := useOwnConsole(); err != nil {
		panic(err)
	}

	library, err := windows.LoadLibrary(filepath.Join(binDir, "dedicated.dll"))
	if err != nil {
		panic(err)
	}
	succeed := syscall.NewCallback(func() uintptr { return 1 })
	for _, name := range []string{"AllocConsole", "FreeConsole"} {
		if err := replaceImport(uintptr(library), "kernel32.dll", name, succeed); err != nil {
			panic(err)
		}
	}
	entry, err := windows.GetProcAddress(library, "DedicatedMain")
	if err != nil {
		panic(err)
	}

	instance, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	commandLine, _ := syscall.BytePtrFromString(strings.Join(os.Args[1:], " "))
	const showNormal = 1
	syscall.SyscallN(entry, instance, 0, uintptr(unsafe.Pointer(commandLine)), showNormal)
}

// useOwnConsole points the standard handles at the process's console. A parent such as Go's
// os/exec passes NUL handles, and the engine's console reads input through the standard input
// handle; with a NUL handle there, its first read fails with
// "CTextConsoleWin32::GetLine: !GetNumberOfConsoleInputEvents".
func useOwnConsole() error {
	handles := []struct {
		std    uint32
		device string
	}{
		{windows.STD_INPUT_HANDLE, "CONIN$"},
		{windows.STD_OUTPUT_HANDLE, "CONOUT$"},
		{windows.STD_ERROR_HANDLE, "CONOUT$"},
	}
	for _, h := range handles {
		name, _ := windows.UTF16PtrFromString(h.device)
		handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			return fmt.Errorf("open %s: %w", h.device, err)
		}
		if err := windows.SetStdHandle(h.std, handle); err != nil {
			return err
		}
	}
	return nil
}

// replaceImport points module's import of dll's function name at to, by rewriting the entry in
// the module's import address table.
func replaceImport(module uintptr, dll, name string, to uintptr) error {
	lfanew := binary.LittleEndian.Uint32(read(module+0x3c, 4))
	// The import directory is the second data directory of a PE32 optional header.
	imports := module + uintptr(binary.LittleEndian.Uint32(read(module+uintptr(lfanew)+0x18+0x60+8, 4)))
	for descriptor := imports; ; descriptor += 20 {
		fields := read(descriptor, 20)
		names, dllName, thunks := binary.LittleEndian.Uint32(fields), binary.LittleEndian.Uint32(fields[12:]), binary.LittleEndian.Uint32(fields[16:])
		if dllName == 0 {
			return fmt.Errorf("%s does not import %s", dll, name)
		}
		if !strings.EqualFold(readString(module+uintptr(dllName)), dll) {
			continue
		}
		for i := uintptr(0); ; i += 4 {
			thunk := binary.LittleEndian.Uint32(read(module+uintptr(names)+i, 4))
			if thunk == 0 {
				break
			}
			if thunk&0x80000000 == 0 && readString(module+uintptr(thunk)+2) == name {
				return write(module+uintptr(thunks)+i, uint32(to))
			}
		}
	}
}

func read(address uintptr, n int) []byte {
	buf := make([]byte, n)
	if err := windows.ReadProcessMemory(windows.CurrentProcess(), address, &buf[0], uintptr(n), nil); err != nil {
		panic(err)
	}
	return buf
}

func readString(address uintptr) string {
	var b strings.Builder
	for ; ; address++ {
		c := read(address, 1)[0]
		if c == 0 {
			return b.String()
		}
		b.WriteByte(c)
	}
}

func write(address uintptr, value uint32) error {
	var old uint32
	if err := windows.VirtualProtect(address, 4, windows.PAGE_READWRITE, &old); err != nil {
		return err
	}
	defer windows.VirtualProtect(address, 4, old, &old)
	return windows.WriteProcessMemory(windows.CurrentProcess(), address, (*byte)(unsafe.Pointer(&value)), 4, nil)
}
