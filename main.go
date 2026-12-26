package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"time"
)

//go:embed react-quiz/dist
var assets embed.FS

func main() {
	noBrowser := flag.Bool("no-browser", false, "print the address without opening a browser")
	noRecovery := flag.Bool("no-recovery", false, "start without reading or writing an active game checkpoint")
	flag.Parse()
	site, err := fs.Sub(assets, "react-quiz/dist")
	if err != nil {
		log.Fatal(err)
	}
	var path, recoveryWarning string
	var saved *recoveryState
	listenPort := "0"
	if !*noRecovery {
		path, err = recoveryFile()
		if err == nil {
			saved, err = readRecovery(path)
		}
		if err != nil {
			log.Printf("Game recovery: %v", err)
			recoveryWarning = "Could not load the game checkpoint. Quiz Night started a new lobby."
		}
		if saved != nil {
			listenPort = saved.Port
		}
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort("0.0.0.0", listenPort))
	if err != nil {
		if saved != nil {
			log.Fatalf("Cannot reopen the saved game on port %s. Close any other app using that port and try again. %v", listenPort, err)
		}
		log.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	url := "http://127.0.0.1:" + port + "/"
	room := newLobby(port)
	room.recoveryPath = path
	room.recoveryWarning = recoveryWarning
	if saved != nil {
		if err := room.restore(*saved); err != nil {
			log.Printf("Game recovery: %v", err)
			room.recoveryWarning = "Could not load the game checkpoint. Quiz Night started a new lobby."
		} else {
			room.resumeTimers()
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", room.socket)
	mux.HandleFunc("GET /qr.png", room.qr)
	mux.HandleFunc("POST /api/authoring/config", room.configureAuthoring)
	mux.HandleFunc("POST /api/authoring/generate", room.generateClues)
	mux.HandleFunc("POST /api/game-files/export", room.exportGameFile)
	mux.HandleFunc("POST /api/game-files/import", room.importGameFile)
	mux.Handle("/", http.FileServerFS(site))
	fmt.Println(url)
	fmt.Println("Quiz Night is running. Press Ctrl+C to stop.")
	if !*noBrowser {
		go openBrowser(url)
	}
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.Serve(listener))
}

func openBrowser(url string) {
	cmd := exec.Command("xdg-open", url)
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	}
	if err := cmd.Run(); err != nil {
		log.Printf("Open %s in your browser (%v)", url, err)
	}
}
