package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel = syscall.NewLazyDLL("kernel32.dll")
	shell  = syscall.NewLazyDLL("shell32.dll")
	ole    = syscall.NewLazyDLL("ole32.dll")
	user   = syscall.NewLazyDLL("user32.dll")

	getDiskFreeSpaceEx   = kernel.NewProc("GetDiskFreeSpaceExW")
	createMutex          = kernel.NewProc("CreateMutexW")
	shGetKnownFolderPath = shell.NewProc("SHGetKnownFolderPath")
	shChangeNotify       = shell.NewProc("SHChangeNotify")
	shellExecute         = shell.NewProc("ShellExecuteW")
	coInitializeEx       = ole.NewProc("CoInitializeEx")
	coUninitialize       = ole.NewProc("CoUninitialize")
	coCreateInstance     = ole.NewProc("CoCreateInstance")
	coTaskMemFree        = ole.NewProc("CoTaskMemFree")
	messageBox           = user.NewProc("MessageBoxW")
)

func space(folder string) (int64, error) {
	p, err := syscall.UTF16PtrFromString(folder)
	if err != nil {
		return 0, err
	}
	var free uint64
	if ok, _, err := getDiskFreeSpaceEx.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), 0, 0); ok == 0 {
		return 0, err
	}
	return int64(min(free, 1<<62)), nil
}

// full says whether an error means that a drive is full.
func full(err error) bool {
	return errors.Is(err, syscall.Errno(112)) || errors.Is(err, syscall.Errno(39))
}

// findPlaces asks Windows, because Documents and the desktop can be moved,
// for example into OneDrive.
func findPlaces() (Places, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Places{}, err
	}
	p := Places{home, filepath.Join(home, "Documents"), filepath.Join(home, "Desktop")}
	if d := knownFolder(syscall.GUID{Data1: 0xFDD39AD0, Data2: 0x238F, Data3: 0x46AF, Data4: [8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7}}); d != "" {
		p.Documents = d
	}
	p.Desktop = knownFolder(syscall.GUID{Data1: 0xB4BFCC3A, Data2: 0xDB2C, Data3: 0x424C, Data4: [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}})
	return p, nil
}

func knownFolder(id syscall.GUID) string {
	var p *uint16
	r, _, _ := shGetKnownFolderPath.Call(uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	defer coTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	if r != 0 || p == nil {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice(p, 32768)[:length(p)])
}

func length(p *uint16) int {
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), 2*n)) != 0 {
		n++
	}
	return n
}

func obsidianOpen() bool {
	h, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	e := syscall.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(h, &e); err == nil; err = syscall.Process32Next(h, &e) {
		if strings.EqualFold(syscall.UTF16ToString(e.ExeFile[:]), "Obsidian.exe") {
			return true
		}
	}
	return false
}

// alone says whether this is the only installer that runs.
func alone() bool {
	p, _ := syscall.UTF16PtrFromString("Second Brain installer is open")
	h, _, err := createMutex.Call(0, 0, uintptr(unsafe.Pointer(p)))
	return h == 0 || err != syscall.ERROR_ALREADY_EXISTS
}

func message(text string) {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString("Second Brain installer")
	messageBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x40|0x10000)
}

// showFolder opens a folder in the File Explorer, or a page in the browser.
func showFolder(p string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	name, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return err
	}
	if r, _, err := shellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(name)), 0, 0, 1); r <= 32 {
		return err
	}
	return nil
}

// showWindow opens the page. Edge can show it without an address bar.
func showWindow(address string) error {
	for _, dir := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		edge := filepath.Join(os.Getenv(dir), "Microsoft", "Edge", "Application", "msedge.exe")
		if os.Getenv(dir) != "" && exists(edge) && exec.Command(edge, "--app="+address).Start() == nil {
			return nil
		}
	}
	return showFolder(address)
}

func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// findPython looks for Thonny first, which brings its own Python, and then for others.
func findPython() Python {
	var folders []string
	add := func(p string) {
		if p = strings.Trim(p, `" `); p != "" && !slices.Contains(folders, p) && !strings.Contains(p, `\WindowsApps`) {
			folders = append(folders, p)
		}
	}
	for _, root := range []syscall.Handle{syscall.HKEY_CURRENT_USER, syscall.HKEY_LOCAL_MACHINE} {
		if p := value(root, `Software\Microsoft\Windows\CurrentVersion\App Paths\thonny.exe`); p != "" {
			add(filepath.Dir(strings.Trim(p, `"`)))
		}
	}
	for _, p := range [][2]string{{"LOCALAPPDATA", `Programs\Thonny`}, {"ProgramFiles", "Thonny"}, {"ProgramFiles(x86)", "Thonny"}} {
		if d := os.Getenv(p[0]); d != "" {
			add(filepath.Join(d, p[1]))
		}
	}
	for _, root := range []syscall.Handle{syscall.HKEY_CURRENT_USER, syscall.HKEY_LOCAL_MACHINE} {
		list := keys(root, `Software\Python\PythonCore`)
		slices.Sort(list)
		slices.Reverse(list)
		for _, v := range list {
			add(strings.TrimRight(value(root, `Software\Python\PythonCore\`+v+`\InstallPath`), `\`))
		}
	}
	return choosePython(folders, askPython)
}

// value reads the main value of a key in the registry.
func value(root syscall.Handle, path string) string {
	p, _ := syscall.UTF16PtrFromString(path)
	var k syscall.Handle
	if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ, &k) != nil {
		return ""
	}
	defer syscall.RegCloseKey(k)
	buf := make([]uint16, 2048)
	size, kind := uint32(len(buf)*2-2), uint32(0)
	if syscall.RegQueryValueEx(k, nil, nil, &kind, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil || kind != syscall.REG_SZ && kind != syscall.REG_EXPAND_SZ {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func keys(root syscall.Handle, path string) (out []string) {
	p, _ := syscall.UTF16PtrFromString(path)
	var k syscall.Handle
	if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ, &k) != nil {
		return nil
	}
	defer syscall.RegCloseKey(k)
	for i := uint32(0); ; i++ {
		buf := make([]uint16, 256)
		n := uint32(len(buf))
		if syscall.RegEnumKeyEx(k, i, &buf[0], &n, nil, nil, nil, nil) != nil {
			return out
		}
		out = append(out, syscall.UTF16ToString(buf))
	}
}

// The two interfaces of a shortcut, as lists of functions in the order that Windows fixes.
type com struct{ table *[24]uintptr }

// The next line keeps what the arguments point to in one place. Without it Go
// may move a variable during the call, and Windows writes where it was before.
//
//go:uintptrescapes
func (c *com) call(n int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(c.table[n], append([]uintptr{uintptr(unsafe.Pointer(c))}, args...)...)
	if int32(r) < 0 {
		return syscall.Errno(uint32(r))
	}
	return nil
}

func newLink() (link *com, err error) {
	class := syscall.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	shellLink := syscall.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	if r, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&class)), 0, 1, uintptr(unsafe.Pointer(&shellLink)), uintptr(unsafe.Pointer(&link))); int32(r) < 0 {
		return nil, syscall.Errno(uint32(r))
	}
	return link, nil
}

// as asks for another interface of the same thing.
func (c *com) as(id *syscall.GUID) (other *com, err error) {
	err = c.call(0, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&other)))
	return other, err
}

// makeLink writes a shortcut.
func makeLink(p string, l Link) error {
	if err := touch("write", p); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := coInitializeEx.Call(0, 2); int32(r) >= 0 {
		defer coUninitialize.Call()
	}
	link, err := newLink()
	if err != nil {
		return err
	}
	defer link.call(2)
	// SetDescription 7, SetWorkingDirectory 9, SetArguments 11, SetPath 20
	for _, s := range []struct {
		n    int
		text string
	}{{20, l.target}, {11, l.arguments}, {9, l.folder}, {7, l.about}} {
		t, err := syscall.UTF16PtrFromString(s.text)
		if err != nil {
			return err
		}
		err = link.call(s.n, uintptr(unsafe.Pointer(t)))
		runtime.KeepAlive(t)
		if err != nil {
			return err
		}
	}
	file, err := link.as(&syscall.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}) // IPersistFile
	if err != nil {
		return err
	}
	defer file.call(2)
	name, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return err
	}
	err = file.call(6, uintptr(unsafe.Pointer(name)), 1) // Save
	runtime.KeepAlive(name)
	shChangeNotify.Call(0x2000, 5, uintptr(unsafe.Pointer(name)), 0) // the File Explorer shows it at once
	return err
}
