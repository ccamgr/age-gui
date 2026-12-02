package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

type launchRequest struct {
	Args []string `json:"args"`
}

func instanceAddress() (string, string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", "", err
	}
	sid := user.User.Sid.String()
	return `\\.\pipe\cc.amgr.apps.age-gui-` + sid, "D:P(A;;GA;;;" + sid + ")", nil
}

func forwardLaunch(path string, args []string) error {
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		timeout := 300 * time.Millisecond
		conn, err := winio.DialPipe(path, &timeout)
		if err == nil {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
			if err = json.NewEncoder(conn).Encode(launchRequest{Args: args}); err != nil {
				return err
			}
			var response string
			if err = json.NewDecoder(conn).Decode(&response); err != nil {
				return err
			}
			if response != "ok" {
				return fmt.Errorf("launch rejected")
			}
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("existing instance unavailable")
}

func listenLaunches(path, security string, handle func([]string)) (net.Listener, error) {
	listener, err := winio.ListenPipe(path, &winio.PipeConfig{SecurityDescriptor: security})
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				var request launchRequest
				if err := json.NewDecoder(io.LimitReader(conn, 1<<20)).Decode(&request); err != nil {
					return
				}
				if len(request.Args) > 0 && (len(request.Args) < 2 || (request.Args[0] != "--encrypt" && request.Args[0] != "--decrypt")) {
					return
				}
				handle(request.Args)
				_ = json.NewEncoder(conn).Encode("ok")
			}()
		}
	}()
	return listener, nil
}
