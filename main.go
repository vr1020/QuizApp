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
	flag.Parse()
	site, err := fs.Sub(assets, "react-quiz/dist")
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		log.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	url := "http://127.0.0.1:" + port + "/"
	room := newLobby(port)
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
