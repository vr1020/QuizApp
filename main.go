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
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	url := "http://" + listener.Addr().String() + "/"
	fmt.Println(url)
	fmt.Println("Quiz Night is running. Press Ctrl+C to stop.")
	if !*noBrowser {
		go openBrowser(url)
	}
	server := &http.Server{Handler: http.FileServerFS(site), ReadHeaderTimeout: 5 * time.Second}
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
