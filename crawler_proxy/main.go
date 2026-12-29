package main

import (
	"context"
	"flag"
	"log"
	"media_harness/crawler_proxy/biz/dal"
	credentialrepo "media_harness/crawler_proxy/biz/dal/repo/credential"
	jobrepo "media_harness/crawler_proxy/biz/dal/repo/job"
	credentialhandler "media_harness/crawler_proxy/biz/handler/credential"
	healthhandler "media_harness/crawler_proxy/biz/handler/health"
	jobhandler "media_harness/crawler_proxy/biz/handler/job"
	"media_harness/crawler_proxy/biz/middleware"
	credentialsvc "media_harness/crawler_proxy/biz/service/credential"
	jobsvc "media_harness/crawler_proxy/biz/service/job"
	identityclient "media_harness/crawler_proxy/biz/shared/client"
	"media_harness/crawler_proxy/biz/shared/engine"
	"media_harness/crawler_proxy/biz/shared/infragrant"
	"media_harness/crawler_proxy/biz/shared/secret"
	"media_harness/crawler_proxy/biz/workflow/collect"
	"media_harness/internal/hertz_infra/config"
	"media_harness/internal/hertz_infra/serverhertz"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

func main() {
	path := flag.String("config", "conf/local.yaml", "startup configuration file")
	flag.Parse()
	cfg, err := config.Load(*path)
	if err != nil {
		log.Fatal(err)
	}

	if cfg.GetDeployment().GetMode() == "infra" {
		// A read-only service never starts the legacy worker, loads cookie
		// material, migrates the DB, or recovers other instances' running jobs.
		auth, err := infragrant.New(cfg.GetIdentity().GetIssuer(), cfg.GetIdentity().GetJwksUrl())
		if err != nil {
			log.Fatal(err)
		}
		db, err := dal.Open(cfg.GetDatabase().GetDsn())
		if err != nil {
			log.Fatal("Infra storage unavailable")
		}
		conn, err := db.DB()
		if err != nil {
			log.Fatal("Infra database connection unavailable")
		}
		defer conn.Close()
		h := serverhertz.New(cfg)
		registerInfra(h, auth, jobsvc.New(jobrepo.New(db)))
		log.Printf("%s: mode=infra address=%s", cfg.GetApp().GetName(), cfg.GetServer().GetAddress())
		h.Spin()
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var workerDone chan struct{}
	var credentials *credentialsvc.Service
	if cfg.GetDatabase().GetEnabled() {
		db, err := dal.Open(cfg.GetDatabase().GetDsn())
		if err != nil {
			log.Fatal(err)
		}
		conn, err := db.DB()
		if err != nil {
			log.Fatal(err)
		}
		defer conn.Close()
		if cfg.GetDatabase().GetMigrateOnStart() {
			if err := dal.Migrate("migrations", cfg.GetDatabase().GetDsn()); err != nil {
				log.Fatal(err)
			}
		}
		repo := credentialrepo.New(db)
		hasCredentials, err := repo.HasCredentials(context.Background())
		if err != nil {
			log.Fatal(err)
		}
		cipher, err := secret.LoadCookieCipher(filepath.Clean(cfg.GetCredential().GetKeyFile()), !hasCredentials)
		if err != nil {
			log.Fatal(err)
		}
		tx := dal.TxRunner{DB: db}
		credentials = credentialsvc.New(repo, tx, cipher)
		credentialhandler.Service = credentials
		tasks := jobrepo.New(db)
		if err := tasks.Recover(ctx); err != nil {
			log.Fatal(err)
		}
		engineConfig := cfg.GetEngine()
		absolute := func(path string) string {
			value, err := filepath.Abs(path)
			if err != nil {
				log.Fatal(err)
			}
			return value
		}
		runner := &engine.Process{Python: absolute(engineConfig.GetPython()), Source: absolute(engineConfig.GetSourceDir()), Data: absolute(engineConfig.GetDataDir()), Script: absolute("script/worker.py"), SignHost: engineConfig.GetSignHost(), SignPort: engineConfig.GetSignPort()}
		workflow := &collect.Workflow{Repo: tasks, Credentials: credentials, Engine: runner}
		jobhandler.Workflow = workflow
		workerDone = make(chan struct{})
		go func() { defer close(workerDone); workflow.Run(ctx) }()
	}
	h := serverhertz.New(cfg)
	if cfg.GetDeployment().GetMode() == "local" {
		h.Use(middleware.LocalAccess(credentials, cfg.GetServer().GetAddress()))
	} else {
		h.Use(middleware.ServerAccess(identityclient.NewIdentity(cfg.GetIdentity().GetBaseUrl(), cfg.GetIdentity().GetDialAddress()), cfg.GetServer().GetPublicOrigin(), credentials != nil))
	}
	healthhandler.DeploymentMode = cfg.GetDeployment().GetMode()
	healthhandler.IdentityURL = cfg.GetIdentity().GetBaseUrl()
	registerLegacy(h)
	log.Printf("%s: mode=%s address=%s", cfg.GetApp().GetName(), cfg.GetDeployment().GetMode(), cfg.GetServer().GetAddress())
	h.Spin()
	stop()
	if workerDone != nil {
		<-workerDone
	}
}
