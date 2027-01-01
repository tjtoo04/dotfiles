package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"os"
)

func main() {
	def := defaultConfig()
	cfg := def
	flag.StringVar(&cfg.Addr, "addr", def.Addr, "listen address")
	flag.StringVar(&cfg.Port, "port", def.Port, "listen port")
	flag.StringVar(&cfg.Root, "root", def.Root, "shared folder")
	flag.StringVar(&cfg.Token, "token", os.Getenv("LOCALSHARE_TOKEN"), "optional shared token")
	flag.DurationVar(&cfg.UploadTTL, "upload-ttl", def.UploadTTL, "lifetime of partial uploads")
	flag.DurationVar(&cfg.CleanInterval, "clean-interval", def.CleanInterval, "interval between cleanup runs")
	flag.Parse()

	srv, err := New(&cfg)
	if err != nil {
		log.Fatal(err)
	}
	addr := net.JoinHostPort(cfg.Addr, cfg.Port)
	log.Printf("localshare listens on %s, root %s", addr, srv.Root())
	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
