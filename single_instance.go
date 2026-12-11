//go:build !js

package mygo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

var singleInstance struct {
	sync.Mutex
	listener net.Listener
	path     string
	socket   os.FileInfo // identifies our socket file at path
	locked   bool
	handlers listeners[func([]string, string)]
}

type secondInstanceMessage struct {
	Args       []string `json:"args"`
	WorkingDir string   `json:"workingDir"`
	// ActivationToken lets the first instance focus a window for this
	// launch on Wayland, which only grants the focus with the launcher's
	// token.
	ActivationToken string `json:"activationToken,omitempty"`
	// Quit asks the first instance to quit (QuitArg).
	Quit bool `json:"quit,omitempty"`
}

// QuitArg, the only argument of a launch, makes RequestSingleInstanceLock
// ask the running instance to quit, as its Quit menu item does, instead of
// starting the app: the Windows installer of mygo build runs the app's new
// executable so before it replaces the files, and the uninstaller the
// installed one before it removes them. The launch exits with status 0
// once no instance runs, or 1 when one still does after quitWait, as when
// the user kept it open over unsaved changes or an instance of a version
// without QuitArg runs. An app that takes no lock exits at Run.
const QuitArg = "--mygo-quit"

// quitAck is the first instance's answer to Quit.
const quitAck = "quitting"

// quitWait is how long a QuitArg launch waits for the instance to quit.
var quitWait = 10 * time.Second

// quitBySecondInstance quits the app for a QuitArg launch; tests replace it.
var quitBySecondInstance = func() { App.Quit() }

// quitRequested reports whether the app was started with QuitArg.
func quitRequested() bool { return len(os.Args) == 2 && os.Args[1] == QuitArg }

// RequestSingleInstanceLock makes sure a single instance of the app runs.
// It returns true in the first instance. In any later instance it returns
// false after forwarding its command line arguments and working directory to
// the first one (see OnSecondInstance); that instance should then exit:
//
//	if !mygo.App.RequestSingleInstanceLock() {
//		return
//	}
//
// The lock is identified by the application name and, in a packaged app,
// its identifier, and released on quit.
func (a *Application) RequestSingleInstanceLock() bool {
	if os.Getenv("MYGO_GENERATE") != "" {
		return true // Run will only write the TypeScript client.
	}
	singleInstance.Lock()
	defer singleInstance.Unlock()
	if singleInstance.locked {
		return true
	}
	path := singleInstanceSocket(singleInstanceKey(a.Name()))
	if quitRequested() {
		// The questions the app asks before it quits come to the front.
		backend().App().AllowForeground()
		os.Exit(quitFirstInstance(path))
	}
	wd, _ := os.Getwd()
	// Read before GTK starts in this process: it takes the token from the
	// environment.
	token := os.Getenv("XDG_ACTIVATION_TOKEN")
	if token == "" {
		token = os.Getenv("DESKTOP_STARTUP_ID")
	}
	msg, _ := json.Marshal(secondInstanceMessage{Args: os.Args[1:], WorkingDir: wd, ActivationToken: token})
	for attempt := 0; attempt < 5; attempt++ {
		if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
			// Another instance owns the lock: hand over our arguments.
			// On Windows the first instance, in the background, could not
			// bring its windows to the front from OnSecondInstance: this
			// launch, which the user just started, passes its right to
			// the foreground on before it exits.
			backend().App().AllowForeground()
			_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
			_, _ = conn.Write(msg)
			if uc, ok := conn.(*net.UnixConn); ok {
				_ = uc.CloseWrite()
			}
			_, _ = io.Copy(io.Discard, conn) // wait until it was read
			conn.Close()
			if launchedByDev() {
				// mygo dev would only see the app exit.
				log.Printf("mygo: %s is already running: handed the command line over to it (RequestSingleInstanceLock)", a.Name())
			}
			return false
		}
		// Nobody answers: remove a stale socket left by a crash and take
		// over. If another instance wins the race, Listen fails and the next
		// attempt connects to it.
		_ = os.Remove(path)
		ln, err := net.Listen("unix", path)
		if err == nil {
			// The socket file is removed on release, and only if it is
			// still ours: an instance that found it stale may have
			// replaced it.
			ln.(*net.UnixListener).SetUnlinkOnClose(false)
			singleInstance.socket, _ = os.Stat(path)
			singleInstance.listener, singleInstance.path, singleInstance.locked = ln, path, true
			go acceptSecondInstances(ln)
			a.OnQuit(releaseSingleInstanceLock)
			return true
		}
		// Windows reports WSAEADDRINUSE.
		if !errors.Is(err, syscall.EADDRINUSE) && !errors.Is(err, syscall.Errno(10048)) {
			// Locking is not possible here (e.g. read-only temp dir):
			// behave as if this were the only instance.
			return true
		}
		time.Sleep(time.Duration(attempt+1) * 20 * time.Millisecond)
	}
	return true
}

// quitFirstInstance asks the instance that listens at path to quit, and
// returns the exit status of a QuitArg launch: 0 once it no longer
// listens, which it stops doing as it quits, or none did; 1 when it did
// not answer that it quits, or still listens after quitWait.
func quitFirstInstance(path string) int {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return 0
	}
	msg, _ := json.Marshal(secondInstanceMessage{Quit: true})
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	_, _ = conn.Write(msg)
	if uc, ok := conn.(*net.UnixConn); ok {
		_ = uc.CloseWrite()
	}
	answer, _ := io.ReadAll(io.LimitReader(conn, 64))
	conn.Close()
	if string(answer) != quitAck {
		return 1 // a version without QuitArg, which took it for a launch
	}
	deadline := time.Now().Add(quitWait)
	for {
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err != nil {
			return 0
		}
		conn.Close()
		if time.Now().After(deadline) {
			return 1
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// OnSecondInstance is called in the first instance when another instance
// was started and called RequestSingleInstanceLock. Apps usually focus
// their main window here.
func (a *Application) OnSecondInstance(fn func(args []string, workingDir string)) (off func()) {
	return singleInstance.handlers.add(fn, false)
}

func acceptSecondInstances(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
			data, err := io.ReadAll(io.LimitReader(conn, 1<<20))
			if err != nil {
				return
			}
			var msg secondInstanceMessage
			if json.Unmarshal(data, &msg) != nil {
				return
			}
			if msg.Quit {
				_, _ = conn.Write([]byte(quitAck))
				singleInstance.Lock()
				quit := quitBySecondInstance
				singleInstance.Unlock()
				quit()
				return
			}
			postMain(func() {
				backend().App().WithActivationToken(msg.ActivationToken, func() {
					for _, fn := range singleInstance.handlers.snapshot() {
						fn(msg.Args, msg.WorkingDir)
					}
					deliverArgs(msg.Args, msg.WorkingDir)
				})
			})
		}()
	}
}

func releaseSingleInstanceLock() {
	singleInstance.Lock()
	defer singleInstance.Unlock()
	if singleInstance.listener != nil {
		singleInstance.listener.Close()
		if fi, err := os.Stat(singleInstance.path); err == nil && singleInstance.socket != nil && os.SameFile(fi, singleInstance.socket) {
			_ = os.Remove(singleInstance.path)
		}
		singleInstance.listener, singleInstance.socket, singleInstance.locked = nil, nil, false
	}
}

// singleInstanceKey identifies the lock of the app named name. The
// identifier keeps the development app of mygo dev ("<identifier>.dev")
// apart from the installed app when both call SetName with the same name.
func singleInstanceKey(name string) string {
	if info, ok := packageInfo(); ok && info.Identifier != "" {
		return info.Identifier + "\n" + name
	}
	return name
}

// singleInstanceSocket returns a short per-user socket path; Unix socket
// paths are limited to about 100 bytes.
func singleInstanceSocket(name string) string {
	sum := sha256.Sum256([]byte(name))
	file := "mygo-" + strconv.Itoa(os.Getuid()) + "-" + hex.EncodeToString(sum[:6]) + ".sock"
	for _, dir := range []string{os.Getenv("XDG_RUNTIME_DIR"), os.TempDir(), "/tmp"} {
		if dir != "" && len(filepath.Join(dir, file)) < 100 {
			return filepath.Join(dir, file)
		}
	}
	return filepath.Join("/tmp", file)
}
