//go:build windows

package dedicated

import (
	"crypto/rand"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/rcon"
)

// NewPool returns a pool that runs config.Dir's srcds.exe. The stub passes its arguments to the
// engine as one space-separated line, so config.Dir must not contain spaces.
func NewPool(config Config) (*Pool, error) {
	if strings.ContainsAny(config.Dir, " \t") {
		return nil, fmt.Errorf("dedicated server folder %q contains a space", config.Dir)
	}
	if _, err := os.Stat(filepath.Join(config.Dir, "srcds.exe")); err != nil {
		return nil, err
	}
	job, err := killOnCloseJob()
	if err != nil {
		return nil, err
	}

	start := func(port uint16, password string) (process, error) { return startServer(config, job, port, password) }
	return newPool(config, start, queryStatus, rand.Text), nil
}

// killOnCloseJob returns a job object whose processes the system kills when the job's last
// handle closes, which happens when this process exits, however it exits.
func killOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

// startServer runs a server on port in job. It loads c1m1_hotel; a room's reservation changes
// the map. Every server appends its console to the tree's left4dead2\console.log (-condebug).
func startServer(config Config, job windows.Handle, port uint16, password string) (process, error) {
	args := []string{filepath.Join(config.Dir, "srcds.exe"),
		"-console", "-condebug", "-game", "left4dead2", "-basedir", config.Dir, "-insecure",
		"+ip", config.IP.String(), "-port", strconv.Itoa(int(port)),
		"+sv_lan", "1", "+rcon_password", password, "+map", "c1m1_hotel"}
	env := append(os.Environ(), "L4DS_DIR="+config.Dir)
	if config.ShowConsoles {
		return startInWindow(config.Dir, args, env, job)
	}
	return startInPseudoConsole(config.Dir, args, env, job)
}

// startInWindow runs args in a console window of its own.
func startInWindow(dir string, args, env []string, job windows.Handle) (process, error) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir, cmd.Env = dir, env
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	if err := assign(job, cmd.Process.Pid); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return nil, fmt.Errorf("add server to job: %w", err)
	}

	p := &cmdProcess{cmd: cmd, done: make(chan struct{})}
	go func() {
		cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

func assign(job windows.Handle, pid int) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	return windows.AssignProcessToJobObject(job, process)
}

type cmdProcess struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func (p *cmdProcess) Kill()                 { p.cmd.Process.Kill() }
func (p *cmdProcess) Done() <-chan struct{} { return p.done }

// startInPseudoConsole runs args in a pseudoconsole, a console with no window, so a server
// starting never opens a window or takes the focus: a console of its own, even one asked to start
// hidden, is shown by a default terminal such as Windows Terminal. The process starts suspended
// and joins job before it runs.
func startInPseudoConsole(dir string, args, env []string, job windows.Handle) (process, error) {
	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		windows.CloseHandle(inRead)
		windows.CloseHandle(inWrite)
		return nil, err
	}
	var console windows.Handle
	err := windows.CreatePseudoConsole(windows.Coord{X: 120, Y: 40}, inRead, outWrite, 0, &console)
	windows.CloseHandle(inRead)
	windows.CloseHandle(outWrite)
	if err != nil {
		windows.CloseHandle(inWrite)
		windows.CloseHandle(outRead)
		return nil, err
	}
	// The console writes its screen to the output pipe and stalls when the pipe fills; the
	// server's text reaches console.log through -condebug instead.
	go io.Copy(io.Discard, os.NewFile(uintptr(outRead), "pseudoconsole output"))

	p := &consoleProcess{console: console, input: inWrite, done: make(chan struct{})}
	if err := p.create(dir, args, env, job); err != nil {
		p.release()
		return nil, err
	}
	go func() {
		windows.WaitForSingleObject(p.handle, windows.INFINITE)
		p.release()
		close(p.done)
	}()
	return p, nil
}

type consoleProcess struct {
	console windows.Handle
	input   windows.Handle
	done    chan struct{}

	mu     sync.Mutex
	handle windows.Handle // 0 once released
}

func (p *consoleProcess) create(dir string, args, env []string, job windows.Handle) error {
	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return err
	}
	defer attributes.Delete()
	// The attribute's value is the console handle itself, passed where a pointer goes.
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&p.console)), unsafe.Sizeof(p.console)); err != nil {
		return err
	}
	startup := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	startup.Cb = uint32(unsafe.Sizeof(startup))

	commandLine, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return err
	}
	directory, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	block := environmentBlock(env)
	var info windows.ProcessInformation
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_SUSPENDED | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcess(nil, commandLine, nil, nil, false, flags, &block[0], directory, &startup.StartupInfo, &info); err != nil {
		return err
	}
	defer windows.CloseHandle(info.Thread)
	p.handle = info.Process
	if err := windows.AssignProcessToJobObject(job, info.Process); err != nil {
		windows.TerminateProcess(info.Process, 1)
		return fmt.Errorf("add server to job: %w", err)
	}
	if _, err := windows.ResumeThread(info.Thread); err != nil {
		windows.TerminateProcess(info.Process, 1)
		return err
	}
	return nil
}

// environmentBlock returns env as a Unicode environment block: each variable NUL-terminated,
// then a final NUL.
func environmentBlock(env []string) []uint16 {
	var block []uint16
	for _, variable := range env {
		block = append(block, utf16.Encode([]rune(variable))...)
		block = append(block, 0)
	}
	return append(block, 0)
}

func (p *consoleProcess) release() {
	windows.ClosePseudoConsole(p.console)
	windows.CloseHandle(p.input)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handle != 0 {
		windows.CloseHandle(p.handle)
		p.handle = 0
	}
}

// Kill ends the process unless it has ended and its handle is closed, so a later handle with the
// same value is never touched.
func (p *consoleProcess) Kill() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handle != 0 {
		windows.TerminateProcess(p.handle, 1)
	}
}

func (p *consoleProcess) Done() <-chan struct{} { return p.done }

func queryStatus(address netip.AddrPort, password string) (Status, error) {
	client, err := rcon.Dial(address.String(), password, 2*time.Second)
	if err != nil {
		return Status{}, err
	}
	defer client.Close()

	output, err := client.Exec("status")
	if err != nil {
		return Status{}, err
	}
	return ParseStatus(output), nil
}
