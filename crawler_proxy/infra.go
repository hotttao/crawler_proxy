package main

import (
	"context"
	"crypto/cipher"
	"errors"
	"log"
	"path/filepath"
	"sync"
	"time"

	"gorm.io/gorm"
	"media_harness/crawler_proxy/biz/dal"
	credentialrepo "media_harness/crawler_proxy/biz/dal/repo/credential"
	jobrepo "media_harness/crawler_proxy/biz/dal/repo/job"
	panel "media_harness/crawler_proxy/biz/handler/infra"
	credsvc "media_harness/crawler_proxy/biz/service/credential"
	jobsvc "media_harness/crawler_proxy/biz/service/job"
	"media_harness/crawler_proxy/biz/shared/engine"
	"media_harness/crawler_proxy/biz/shared/infragrant"
	"media_harness/crawler_proxy/biz/shared/secret"
	"media_harness/crawler_proxy/biz/workflow/authorize"
	"media_harness/crawler_proxy/biz/workflow/collect"
	configpb "media_harness/internal/hertz_gen/config"
	"media_harness/internal/hertz_infra/serverhertz"
)

func process(cfg *configpb.Config) *engine.Process {
	ec := cfg.GetEngine()
	absolute := func(s string) string {
		path, err := filepath.Abs(s)
		if err != nil {
			log.Fatal("invalid engine path")
		}
		return path
	}
	return &engine.Process{Python: absolute(ec.GetPython()), Source: absolute(ec.GetSourceDir()),
		Data: absolute(ec.GetDataDir()), Script: absolute("script/worker.py"),
		SignHost: ec.GetSignHost(), SignPort: ec.GetSignPort(), Isolated: cfg.GetDeployment().GetMode() == "infra"}
}

func services(db *gorm.DB, manage bool, key cipher.AEAD, verifier authorize.Verifier, runner collect.Engine) (panel.Services, *collect.Infra) {
	tx := dal.TxRunner{DB: db}
	repo := jobrepo.New(db)
	credentials := credentialrepo.New(db)
	accounts := authorize.New(credentials, tx, key, verifier, repo)
	tasks := collect.New(repo, tx, accounts, runner)
	issue := manage && key != nil && verifier != nil
	return panel.Services{
		Sites: credsvc.NewSites(credentials), Jobs: jobsvc.New(repo), Accounts: accounts, Tasks: tasks,
		Manage: manage, Enrollment: issue, Execution: issue && runner != nil,
	}, tasks
}

func serveInfra(cfg *configpb.Config, verifier authorize.Verifier) error {
	auth, err := infragrant.New(cfg.Identity.Issuer, cfg.Identity.JwksUrl)
	if err != nil {
		return err
	}
	db, err := dal.Open(cfg.Database.Dsn)
	if err != nil {
		return errors.New("Infra storage unavailable")
	}
	conn, err := db.DB()
	if err != nil {
		return errors.New("Infra connection unavailable")
	}
	defer conn.Close()
	var key cipher.AEAD
	var runner collect.Engine
	if cfg.Deployment.Execute {
		if verifier == nil {
			return errors.New("Infra execution requires a trusted consent verifier")
		}
		key, err = secret.LoadCookieCipher(cfg.Credential.KeyFile, false)
		if err != nil {
			return errors.New("Infra execution key unavailable")
		}
		runner = process(cfg)
	}
	api, worker := services(db, cfg.Deployment.Manage, key, verifier, runner)
	api.Bridge = cfg.Deployment.Bridge
	worker.Pause()
	h := serverhertz.New(cfg)
	registerInfra(h, auth, api)
	ctx, stop := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	if api.Manage {
		wg.Go(func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if err := api.Accounts.Expire(ctx); err != nil && ctx.Err() == nil {
						log.Print("authorization expiry check failed")
					}
				}
			}
		})
	}
	if api.Execution {
		wg.Go(func() {
			if err := worker.Run(ctx); err != nil && ctx.Err() == nil {
				// Keep authenticated queries and revocation available.
				log.Print("Infra worker unavailable, new submissions paused")
			}
		})
	}
	log.Printf("%s: mode=infra address=%s manage=%t execution=%t", cfg.App.Name, cfg.Server.Address, api.Manage, api.Execution)
	h.Spin()
	stop()
	wg.Wait()
	return nil
}
