package main

import (
	"flag"
	"log"
	"media_harness/hertz_infra/config"
	"media_harness/hertz_infra/serverhertz"
)

func main() {
	path := flag.String("config", "conf/local.yaml", "startup configuration file")
	flag.Parse()
	cfg, err := config.Load(*path)
	if err != nil {
		log.Fatal(err)
	}
	h := serverhertz.New(cfg)
	register(h)
	log.Printf("%s: mode=%s address=%s", cfg.GetApp().GetName(), cfg.GetDeployment().GetMode(), cfg.GetServer().GetAddress())
	h.Spin()
}
