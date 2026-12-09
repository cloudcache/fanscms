package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"cms/internal/admin"
	"cms/internal/audit"
	"cms/internal/auth"
	"cms/internal/block"
	"cms/internal/build"
	"cms/internal/caddy"
	"cms/internal/collab"
	"cms/internal/comment"
	appconfig "cms/internal/config"
	"cms/internal/content"
	"cms/internal/creator"
	"cms/internal/curation"
	"cms/internal/importer"
	"cms/internal/install"
	"cms/internal/media"
	"cms/internal/memberhook"
	"cms/internal/migrate"
	"cms/internal/moderation"
	"cms/internal/newsletter"
	"cms/internal/notify"
	"cms/internal/payment"
	"cms/internal/plangate"
	"cms/internal/purchase"
	"cms/internal/reaction"
	"cms/internal/render"
	"cms/internal/scheduler"
	"cms/internal/siteconfig"
	"cms/internal/subscription"
	"cms/internal/taxonomy"
	tmpl "cms/internal/template"
	"cms/internal/tenant"
	"cms/internal/tenant/gormtenant"
	"cms/internal/user"
	"cms/internal/wallet"
	"cms/internal/workspace"
	"cms/pkg/mailer"
	"cms/pkg/middleware"
	"cms/pkg/mq"
	"cms/pkg/storage"
	"cms/pkg/tenantfs"
	"cms/pkg/utils"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// collectCaddyDynamicBindings is DEPRECATED — kept as dead code for reference.
// With cms-router handling all tenant routing, Caddy no longer needs per-domain config.
// nolint:unused
func collectCaddyDynamicBindings(db *gorm.DB, platformDomain string) ([]caddy.DomainBinding, error) {
	allBindings := make(map[string]caddy.DomainBinding)

	var platformBindings []caddy.DomainBinding
	if err := db.Raw(`
		SELECT
			CONCAT(COALESCE(NULLIF(t.platform_subdomain, ''), t.slug), '.', ?) AS domain,
			t.slug AS tenant_slug
		FROM tenants t
		WHERE t.deleted_at IS NULL
		  AND t.status = 'active'
		  AND COALESCE(NULLIF(t.platform_subdomain, ''), t.slug) <> ''`,
		platformDomain,
	).Scan(&platformBindings).Error; err != nil {
		return nil, err
	}
	for _, b := range platformBindings {
		key := strings.TrimSpace(strings.ToLower(b.Domain))
		if key == "" {
			continue
		}
		allBindings[key] = caddy.DomainBinding{
			Domain:     key,
			TenantSlug: b.TenantSlug,
		}
	}

	var verifiedDomains []caddy.DomainBinding
	if err := db.Raw(`
		SELECT td.domain AS domain, t.slug AS tenant_slug
		FROM tenant_domains td
		JOIN tenants t ON t.id = td.tenant_id AND t.deleted_at IS NULL
		WHERE td.ssl_status IN ('active','verifying','provisioning') AND t.status = 'active'`,
	).Scan(&verifiedDomains).Error; err != nil {
		return nil, err
	}
	for _, b := range verifiedDomains {
		key := strings.TrimSpace(strings.ToLower(b.Domain))
		if key == "" {
			continue
		}
		allBindings[key] = caddy.DomainBinding{
			Domain:     key,
			TenantSlug: b.TenantSlug,
		}
	}

	merged := make([]caddy.DomainBinding, 0, len(allBindings))
	for _, b := range allBindings {
		merged = append(merged, b)
	}
	return merged, nil
}

// syncCaddyWithFallback is DEPRECATED — kept as dead code for reference.
// nolint:unused
func syncCaddyWithFallback(manager *caddy.Manager, dynamicBindings []caddy.DomainBinding, reason string) bool {
	if err := manager.SyncDomains(dynamicBindings); err != nil {
		log.Printf("WARNING: failed to sync Caddy domains (%s): %v", reason, err)
		if fallbackErr := manager.SyncDomains(nil); fallbackErr != nil {
			log.Printf("ERROR: failed to apply Caddy static-only fallback (%s): %v", reason, fallbackErr)
			return false
		}
		log.Printf("Caddy: static-only fallback applied (%s)", reason)
		return true
	}
	log.Printf("Caddy: synced %d dynamic domain bindings (%s)", len(dynamicBindings), reason)
	return true
}

func main() {
	// Load config
	configPath := os.Getenv("CMS_CONFIG")
	if configPath == "" {
		configPath = "config/config.yaml"
	}

	// ── Install-mode detection ───────────────────────────────────────────────
	// If the system has not been installed yet (no lock file), start a minimal
	// router that only serves the install wizard API + static frontend assets.
	// The process must be restarted after install to boot normally.
	if !install.IsInstalled() {
		log.Println("[install] system not yet installed — starting install wizard mode")

		initSQLPath := os.Getenv("CMS_INIT_SQL")
		if initSQLPath == "" {
			initSQLPath = "migrations/init.sql"
		}

		r := gin.Default()
		r.Use(middleware.CORS())

		installHandler := install.NewHandler(initSQLPath, configPath)
		installHandler.RegisterRoutes(r)

		// Serve Next.js static export from ./frontend/out if present
		r.Static("/install", "./frontend/out/install")
		r.NoRoute(func(c *gin.Context) {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"code":    50301,
				"message": "系统尚未安装，请访问 /install 完成安装向导",
			})
		})

		port := os.Getenv("CMS_PORT")
		if port == "" {
			port = "8080"
		}
		log.Printf("[install] install wizard listening on :%s", port)
		if err := r.Run(":" + port); err != nil {
			log.Fatalf("[install] server failed: %v", err)
		}
		return
	}

	cfg, err := appconfig.Load(configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// Validate critical config
	if cfg.JWT.Secret == "" {
		log.Fatalf("JWT secret is empty! Set JWT_SECRET env var or configure jwt.secret in config.yaml")
	}
	if cfg.Database.DSN == "" {
		log.Fatalf("Database DSN is empty! Set DB_DSN env var or configure database.dsn in config.yaml")
	}
	// Fail closed in production: internal service-to-service auth must not be optional.
	// An empty internal_key / on_demand_ask_token disables the request guards on the
	// /internal/* endpoints (paywall access-check, on-demand TLS issuance), leaving them
	// unauthenticated. In debug mode they may be empty for local convenience.
	if cfg.Server.Mode == "release" {
		if strings.TrimSpace(cfg.Server.InternalKey) == "" {
			log.Fatalf("server.internal_key is empty in release mode: /internal/router/access-check would be unauthenticated. Set server.internal_key (e.g. via ${INTERNAL_KEY}).")
		}
		if cfg.Caddy.OnDemandEnabled && strings.TrimSpace(cfg.Caddy.OnDemandAskToken) == "" {
			log.Fatalf("caddy.on_demand_ask_token is empty in release mode while on-demand TLS is enabled: the on-demand-check endpoint would be unauthenticated. Set caddy.on_demand_ask_token.")
		}
		if len(strings.TrimSpace(cfg.JWT.Secret)) < 32 {
			log.Fatalf("jwt.secret is too short for release mode (need >= 32 chars). Set a strong, rotated secret via ${JWT_SECRET}.")
		}
	}
	if cfg.Caddy.OnDemandEnabled && strings.TrimSpace(cfg.Caddy.OnDemandAskURL) == "" {
		baseAsk := fmt.Sprintf("http://%s/api/v1/internal/caddy/on-demand-check", cfg.Caddy.BackendAddr)
		if token := strings.TrimSpace(cfg.Caddy.OnDemandAskToken); token != "" {
			baseAsk = baseAsk + "?token=" + token
		}
		cfg.Caddy.OnDemandAskURL = baseAsk
	}
	if cfg.Caddy.OnDemandEnabled {
		askURL := strings.TrimSpace(cfg.Caddy.OnDemandAskURL)
		if strings.HasPrefix(askURL, "//") {
			askURL = "http:" + askURL
		} else if askURL != "" && !strings.HasPrefix(askURL, "http://") && !strings.HasPrefix(askURL, "https://") {
			askURL = "http://" + askURL
		}
		cfg.Caddy.OnDemandAskURL = askURL
	}

	// Connect database
	// Use Error-level GORM logger to suppress noisy "record not found" warnings
	// that are expected in normal operation (e.g. existence checks).
	db, err := gorm.Open(mysql.Open(cfg.Database.DSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Error),
	})
	if err != nil {
		log.Fatalf("failed to connect database: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.Database.ConnMaxLifetime)

	// Multi-tenant isolation plugin. Auto-injects tenant_id on tenant-scoped models
	// (those implementing gormtenant.TenantScoped) when a tenant is present on the query
	// context. Mode is set via TENANT_ISOLATION_MODE (off|observe|enforce); default is
	// "observe" (logs, changes nothing) because enforcement first requires query sites to
	// adopt db.WithContext(ctx) — see docs/reviews/08-plan-tenant-isolation.md.
	if err := db.Use(gormtenant.New(gormtenant.ParseMode(os.Getenv("TENANT_ISOLATION_MODE")))); err != nil {
		log.Fatalf("failed to register tenant isolation plugin: %v", err)
	}

	// Apply pending versioned migrations (report 12 §P0-6). Baselines an existing
	// install on first run; applies new migrations in order thereafter. Fail-fast so
	// the server never serves on a half-migrated schema.
	migrationsDir := os.Getenv("CMS_MIGRATIONS_DIR")
	if migrationsDir == "" {
		migrationsDir = "migrations"
	}
	if err := migrate.Run(db, migrationsDir); err != nil {
		log.Fatalf("migration failed: %v", err)
	}

	// Load admin-domain capability cache (finance/editor role gating — report 11 §A).
	if err := middleware.InitAdminCapabilities(db); err != nil {
		log.Printf("warning: failed to load admin capabilities (finance/editor gating may deny): %v", err)
	}

	// Init storage
	localStorage := storage.NewLocalStorage(cfg.Storage.Local.BasePath, "/api/v1/media")

	// Init repositories
	mediaRepo := media.NewMediaRepository(db)
	commentRepo := comment.NewCommentRepository(db)
	reactionRepo := reaction.NewReactionRepository(db)
	categoryRepo := taxonomy.NewCategoryRepository(db)
	tagRepo := taxonomy.NewTagRepository(db)
	// Init services
	authService := auth.NewAuthService(db, cfg)
	userService := user.NewUserService(db)
	contentService := content.NewContentService(db)
	markdownService := block.NewMarkdownService(db, cfg.ContentFile.BasePath, localStorage)
	mediaService := media.NewMediaService(mediaRepo, localStorage, &cfg.Media)
	taxonomyService := taxonomy.NewTaxonomyService(categoryRepo, tagRepo)
	curationService := curation.NewService(curation.NewRepository(db))
	commentService := comment.NewCommentService(commentRepo, &cfg.Comment)
	reactionService := reaction.NewReactionService(reactionRepo, db)

	// Transactional email (report 12 §P1). When SMTP is configured, wire the real
	// mailer into auth (password reset) and collaborators; otherwise services keep
	// their log-only fallback.
	var mailSender mailer.Sender
	if strings.EqualFold(strings.TrimSpace(cfg.Email.Provider), "resend") {
		mailSender = mailer.NewResend(mailer.ResendConfig{
			APIKey:   cfg.Email.ResendAPIKey,
			From:     cfg.Email.From,
			FromName: cfg.Email.FromName,
			BaseURL:  cfg.Email.ResendBaseURL,
		})
	} else {
		mailSender = mailer.NewSMTP(mailer.Config{
			Host: cfg.Email.Host, Port: cfg.Email.Port,
			Username: cfg.Email.Username, Password: cfg.Email.Password,
			From: cfg.Email.From, FromName: cfg.Email.FromName, TLS: cfg.Email.TLS,
		})
	}
	if mailSender.Enabled() {
		authService.SetMailer(authMailer{m: mailSender})
		log.Printf("[mail] mailer enabled (provider=%s)", cfg.Email.Provider)
	} else {
		log.Printf("[mail] mailer not configured — transactional email uses log fallback")
	}
	newsletterService := newsletter.NewService(db, mailSender, cfg.JWT.Secret, os.Getenv("FRONTEND_BASE_URL"))
	newsletterHandler := newsletter.NewHandler(newsletterService, db)
	memberhookService := memberhook.NewService(db)
	memberhookHandler := memberhook.NewHandler(memberhookService, db)
	newsletterService.SetEventEmitter(memberhookService)

	// Platform payment gateways are configured by admin via /admin/configs (stored in site_configs table).
	// No gateway credentials should be placed in config.yaml.
	// GetPlatformGateway() reads dynamically from DB on each call.
	webhookSecret := os.Getenv("PAYMENT_WEBHOOK_SECRET")
	paymentRegistry := payment.NewRegistry(db)
	subscriptionService := subscription.NewService(db, webhookSecret, paymentRegistry)
	auditService := audit.NewService(db)
	siteConfigService := siteconfig.NewService(db)
	moderationResolver := moderation.NewResolver(db, siteConfigService)
	featureGate := plangate.NewGate(db)
	tenantService := tenant.NewService(db)

	// Caddy: with cms-router handling all tenant routing, Caddy is now TLS-only.
	// We only need the AskValidator for on-demand TLS certificate validation.
	// No more per-domain config push, no Manager.SyncDomains(), no startup sync loop.
	caddyCfg := caddy.Config{
		AdminAPI:            cfg.Caddy.AdminAPI,
		BackendAddr:         cfg.Caddy.BackendAddr,
		PlatformDomain:      cfg.Server.PlatformDomain,
		Enabled:             cfg.Caddy.Enabled,
		OnDemandEnabled:     cfg.Caddy.OnDemandEnabled,
		OnDemandAskURL:      cfg.Caddy.OnDemandAskURL,
		OnDemandAskToken:    cfg.Caddy.OnDemandAskToken,
		OnDemandRateLimit:   cfg.Caddy.OnDemandRateLimit,
		OnDemandAllowedIPs:  cfg.Caddy.OnDemandAllowedIPs,
		OnDemandAllowSuffix: cfg.Caddy.OnDemandAllowSuffix,
	}
	caddyAskValidator := caddy.NewAskValidator(db, caddyCfg)
	contentService.SetModerator(moderationResolver)
	commentService.SetModerator(moderationResolver)

	// Per-tenant filesystem manager
	tenantFS := tenantfs.NewManager(cfg.TenantData.TenantDataRoot, cfg.Template.ThemesDir)
	workspaceService := workspace.NewService(db, tenantFS)
	tenantService.SetWorkspaceBootstrapper(workspaceService.BootstrapTenantTx)

	// Derive cookie domain for cross-subdomain auth (e.g. ".example.com").
	ssgCookieDomain := ""
	if pd := strings.TrimSpace(cfg.Server.PlatformDomain); pd != "" {
		ssgCookieDomain = "." + strings.ToLower(pd)
	}

	// SSG config (needed by content/creator handlers for build triggers)
	ssgConfig := &render.SSGConfig{
		EngineType:   cfg.Template.Engine,
		ThemesDir:    cfg.Template.ThemesDir,
		ActiveTheme:  cfg.Template.Theme,
		OutputDir:    cfg.Template.OutputDir,
		BaseURL:      cfg.Template.BaseURL,
		PlatformURL:  cfg.Template.PlatformURL,
		CookieDomain: ssgCookieDomain,
		ContentDir:   cfg.ContentFile.BasePath,
		PerPage:      cfg.Template.PerPage,
		TenantFS:     tenantFS,
	}

	// Init MQ publisher (optional — gracefully degrades if RabbitMQ not configured)
	var buildPublisher *build.BuildPublisher
	if cfg.RabbitMQ.Enabled && cfg.RabbitMQ.URL != "" {
		mqConn, mqErr := mq.NewConnection(cfg.RabbitMQ.URL)
		if mqErr != nil {
			log.Printf("WARNING: failed to connect to RabbitMQ: %v — builds will use in-process fallback", mqErr)
			buildPublisher = build.NewBuildPublisher(db, nil)
		} else {
			if topErr := mq.DeclareTopology(mqConn); topErr != nil {
				log.Printf("WARNING: failed to declare MQ topology: %v", topErr)
			}
			pub, pubErr := mq.NewPublisher(mqConn)
			if pubErr != nil {
				log.Printf("WARNING: failed to create MQ publisher: %v", pubErr)
				buildPublisher = build.NewBuildPublisher(db, nil)
			} else {
				buildPublisher = build.NewBuildPublisher(db, pub)
				log.Println("RabbitMQ publisher initialized")
			}
		}
	} else {
		buildPublisher = build.NewBuildPublisher(db, nil)
		log.Println("RabbitMQ not configured — build publisher in no-op mode")
	}
	buildPublisher.SetWorkspaceService(workspaceService)

	// Init handlers
	frontendBase := strings.TrimSpace(os.Getenv("FRONTEND_BASE_URL"))
	if frontendBase == "" {
		frontendBase = strings.TrimSpace(cfg.Template.PlatformURL)
	}
	authHandler := auth.NewAuthHandler(authService, frontendBase)
	userHandler := user.NewUserHandler(userService, cfg.Security.BcryptCost)
	contentHandler := content.NewContentHandler(db, buildPublisher, markdownService, workspaceService)
	markdownHandler := block.NewMarkdownHandler(markdownService, func(ctx context.Context, tenantID uint64, reason string, contentIDs []uint64, revisionID *uint64) {
		if buildPublisher == nil {
			return
		}
		opts := make([]build.BuildOption, 0, 3)
		if len(contentIDs) > 0 {
			opts = append(opts, build.WithContentIDs(contentIDs))
		} else {
			opts = append(opts, build.WithFullRebuild())
		}
		if revisionID != nil && *revisionID > 0 {
			opts = append(opts,
				build.WithWorkspaceRevision(*revisionID),
				build.WithBuildInputMode(build.BuildInputModeOverlay),
				build.WithFullRebuild(),
			)
		}
		buildPublisher.PublishBuild(ctx, tenantID, reason, opts...)
	}, workspaceService)
	mediaHandler := media.NewMediaHandler(mediaService, tenantService)
	taxonomyHandler := taxonomy.NewTaxonomyHandler(taxonomyService, tenantService)
	curationHandler := curation.NewHandler(curationService, tenantService)
	collabService := collab.NewService(
		collab.NewRepository(db),
		func(ctx context.Context, tid uint64) (bool, error) {
			res, err := featureGate.CanUseFeature(ctx, tid, "collaborators")
			if err != nil {
				return false, err
			}
			return res.Allowed, nil
		},
		collabMailerOrNil(mailSender), // real SMTP when configured, else log fallback
		os.Getenv("FRONTEND_BASE_URL"),
	)
	collabHandler := collab.NewHandler(collabService, tenantService)
	commentHandler := comment.NewCommentHandler(commentService)
	reactionHandler := reaction.NewReactionHandler(reactionService)
	subscriptionHandler := subscription.NewHandler(subscriptionService, paymentRegistry)
	renderHandler := render.NewRenderHandler(os.Getenv("INTERNAL_KEY"), db, ssgConfig)
	themeManager := tmpl.NewThemeManager(cfg.Template.ThemesDir, cfg.Template.Theme)
	themeHandler := tmpl.NewThemeHandler(themeManager, cfg.Template.ThemesDir, db, tenantFS, workspaceService)
	auditHandler := audit.NewHandler(auditService)
	siteConfigHandler := siteconfig.NewHandler(siteConfigService)
	adminDashHandler := admin.NewAdminHandler(db)

	// Build system (API endpoints + webhook)
	buildHandler := build.NewHandler(db, buildPublisher, cfg.Template.OutputDir)
	webhookHandler := build.NewWebhookHandler(db, buildPublisher)
	purchaseHandler := purchase.NewHandler(db)
	workspaceHandler := workspace.NewHandler(db, workspaceService, func(ctx context.Context, tenantID uint64, revisionID uint64) (uint64, error) {
		return buildPublisher.PublishBuild(
			ctx,
			tenantID,
			"workspace_rollback",
			build.WithWorkspaceRevision(revisionID),
			build.WithBuildInputMode(build.BuildInputModeOverlay),
			build.WithFullRebuild(),
		)
	})
	workspaceHandler.SetPublishBuildTrigger(func(ctx context.Context, tenantID uint64, revisionID uint64) (uint64, error) {
		return buildPublisher.PublishBuild(
			ctx,
			tenantID,
			"workspace_publish",
			build.WithWorkspaceRevision(revisionID),
			build.WithBuildInputMode(build.BuildInputModeOverlay),
			build.WithFullRebuild(),
		)
	})
	workspaceHandler.SetPreviewJWTSecret(cfg.JWT.Secret)

	// Wallet (灵 / Ling) system
	walletService := wallet.NewService(db)
	walletHandler := wallet.NewHandler(walletService)
	walletAdminConfigHandler := wallet.NewAdminConfigHandler(db)
	rechargeService := wallet.NewRechargeService(db, walletService, paymentRegistry)
	rechargeHandler := wallet.NewRechargeHandler(rechargeService)

	// Install recharge webhook hook on subscription service.
	subscriptionService.SetRechargeProcessor(&rechargeWebhookAdapter{rs: rechargeService})
	// Credit creator earnings for fiat (gateway) sales — the Ling path credits at
	// purchase time; the fiat webhook path must credit on activation (J1).
	subscriptionService.SetEarningsCreditor(walletService)
	subscriptionService.SetEarningsReverser(walletService)

	// Wire wallet service into purchase and tenant handlers (P3: ling deduction).
	purchaseHandler.SetWalletService(walletService)
	purchaseHandler.SetPaymentRegistry(paymentRegistry)
	purchaseHandler.SetGate(featureGate)

	// Creator system
	creatorService := creator.NewCreatorService(db, tenantFS)
	creatorHandler := creator.NewCreatorHandler(creatorService, contentService, markdownService, db, buildPublisher, workspaceService)
	importService := importer.NewService(db, tenantService, buildPublisher, "./storage/imports", cfg.ContentFile.BasePath)
	importService.SetTenantFS(tenantFS)
	importService.SetWorkspaceService(workspaceService)
	builderConfigPath := os.Getenv("CMS_BUILDER_CONFIG")
	if strings.TrimSpace(builderConfigPath) == "" {
		builderConfigPath = "config/builder.yaml"
	}
	if builderCfg, buildCfgErr := build.LoadBuilderConfig(builderConfigPath); buildCfgErr == nil && builderCfg != nil {
		importService.SetBuilderHugoConfig(builderCfg.Build.Hugo)
	} else if buildCfgErr != nil {
		log.Printf("WARNING: failed to load builder config for importer capability checks: %v", buildCfgErr)
	}
	importHandler := importer.NewHandler(importService)

	// Tenant / sub-site system
	// Pass nil for caddy manager — cms-router now handles all tenant routing.
	// Tenant handler's caddy operations (AddDomainBinding, RemoveDomain, etc.) will be silently skipped.
	tenantHandler := tenant.NewHandler(tenantService, db, cfg.Template.ThemesDir, cfg.Server.PlatformDomain, markdownService, buildPublisher, featureGate, nil, tenantFS, workspaceService)
	memberNotifier := notify.New(db, mailSender, os.Getenv("FRONTEND_BASE_URL"))
	subscriptionService.SetMemberNotifier(memberNotifier)
	tenantHandler.SetMemberNotifier(memberNotifier)
	tenantHandler.SetMemberEventEmitter(memberhookService)
	subscriptionService.SetMemberEventEmitter(memberhookService)
	walletService.SetVisitorRenewalNotifier(memberNotifier)
	tenantHandler.SetWalletService(walletService)
	tenantHandler.SetPaymentRegistry(paymentRegistry)

	// Setup Gin
	if cfg.Server.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	// Only honor X-Forwarded-For from known proxies. Gin's default trusts every
	// proxy, which lets any client spoof its source IP and bypass the IP rate
	// limiter / poison audit logs. Override with TRUSTED_PROXIES (comma-separated
	// IPs/CIDRs; "none" disables forwarding trust). Defaults to loopback + RFC1918.
	trustedProxies := []string{"127.0.0.1", "::1", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"}
	if v, ok := os.LookupEnv("TRUSTED_PROXIES"); ok {
		if t := strings.TrimSpace(v); t == "" || strings.EqualFold(t, "none") {
			trustedProxies = nil
		} else {
			trustedProxies = strings.Split(t, ",")
		}
	}
	if err := r.SetTrustedProxies(trustedProxies); err != nil {
		log.Fatalf("invalid TRUSTED_PROXIES: %v", err)
	}

	// Register custom validators
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		_ = v.RegisterValidation("nav_url", func(fl validator.FieldLevel) bool {
			return tenant.NavURLValidator(fl)
		})
	}

	r.Use(gin.Recovery())
	r.Use(middleware.RequestID())
	r.Use(middleware.Logger())
	r.Use(middleware.CORS())
	workspaceHandler.RegisterPreviewSiteRoutes(r)

	// Return JSON for unmatched routes instead of plain text
	r.NoRoute(func(c *gin.Context) {
		c.JSON(404, gin.H{"code": 40401, "message": "接口不存在"})
	})

	// API v1
	v1 := r.Group("/api/v1")

	// Public group (no auth required)
	publicGroup := v1.Group("")
	publicGroup.Use(middleware.OptionalAuth(cfg.JWT.Secret))
	publicGroup.Use(tenant.Middleware(tenantService, cfg.Server.PlatformDomain))

	// Authenticated group
	authedGroup := v1.Group("")
	authedGroup.Use(middleware.Auth(cfg.JWT.Secret))
	authedGroup.Use(middleware.RequireActiveUser(db))

	// Admin group
	adminGroup := v1.Group("/admin")
	adminGroup.Use(middleware.Auth(cfg.JWT.Secret))
	adminGroup.Use(middleware.RequireActiveUser(db))
	// Audit every admin mutation (report 12 §P0-4).
	adminGroup.Use(auditService.Middleware())

	// Creator group (creator, editor, admin, super_admin)
	creatorGroup := v1.Group("/creator")
	creatorGroup.Use(middleware.Auth(cfg.JWT.Secret))
	creatorGroup.Use(middleware.RequireActiveUser(db))
	// Gate + active-tenant resolution. Allows site owners, platform creator+ roles,
	// and active collaborators (tenant_members via X-Tenant-ID). Resolves the
	// effective tenant + per-tenant role into context and (for collaborators)
	// overrides the request role to the membership role. Replaces RequireCreator.
	// See internal/collab/middleware.go and docs/reviews/11-...md §B.
	creatorGroup.Use(collab.CreatorAccess(db))
	// Hard-gate creator mutations behind email verification (report 12 §P1). Reads
	// pass so the dashboard + verify prompt load; mutations require a verified email.
	creatorGroup.Use(middleware.RequireVerifiedEmail(db))

	// Register routes via each handler's RegisterRoutes
	authHandler.RegisterRoutes(v1, cfg.JWT.Secret)
	userHandler.RegisterRoutes(authedGroup, publicGroup)
	// Members may explicitly opt in to becoming a creator (creates their site).
	authedGroup.POST("/users/me/become-creator", middleware.RequireRole("member"), authHandler.BecomeCreatorHandler)
	contentHandler.RegisterRoutes(adminGroup, publicGroup)
	markdownHandler.RegisterRoutes(adminGroup, publicGroup)
	mediaHandler.RegisterRoutes(authedGroup, publicGroup)
	taxonomyHandler.RegisterPublicRoutes(publicGroup)
	taxonomyHandler.RegisterAdminRoutes(adminGroup)
	taxonomyHandler.RegisterCreatorRoutes(creatorGroup)
	curationHandler.RegisterCreatorRoutes(creatorGroup, tenantHandler.RequireCapability)
	curationHandler.RegisterAdminRoutes(adminGroup)
	collabHandler.RegisterCreatorRoutes(creatorGroup, tenantHandler.RequireCapability)
	collabHandler.RegisterPublicRoutes(publicGroup)
	collabHandler.RegisterAuthedRoutes(authedGroup)
	commentHandler.RegisterPublicRoutes(publicGroup)
	commentHandler.RegisterAdminRoutes(adminGroup)
	reactionHandler.RegisterRoutes(authedGroup)
	subscriptionHandler.RegisterRoutes(publicGroup, authedGroup, adminGroup)
	subscriptionHandler.RegisterWebhookRoutes(v1)
	adminDashHandler.RegisterRoutes(adminGroup)
	auditHandler.RegisterRoutes(adminGroup)
	siteConfigHandler.RegisterRoutes(adminGroup)
	themeHandler.RegisterRoutes(adminGroup)
	creatorHandler.RegisterRoutes(authedGroup, creatorGroup, adminGroup)
	importHandler.RegisterRoutes(creatorGroup, tenantHandler.RequireCapability)
	buildHandler.RegisterRoutes(creatorGroup, adminGroup)
	workspaceHandler.RegisterRoutes(creatorGroup, adminGroup)
	webhookHandler.RegisterRoutes(publicGroup)
	tenantHandler.RegisterRoutes(creatorGroup, publicGroup, adminGroup, authedGroup)
	newsletterHandler.RegisterRoutes(creatorGroup, publicGroup)
	memberhookHandler.RegisterRoutes(creatorGroup)
	purchaseHandler.RegisterRoutes(creatorGroup, authedGroup, publicGroup)
	walletHandler.RegisterRoutes(authedGroup, creatorGroup, adminGroup)
	walletHandler.RegisterWithdrawalRoutes(creatorGroup, adminGroup)
	walletAdminConfigHandler.RegisterRoutes(adminGroup)
	rechargeHandler.RegisterRoutes(authedGroup)

	// Internal routes (no auth, uses internal key)
	internal := v1.Group("/internal")
	{
		// /build and /cache-purge already fail closed inside the handler via
		// verifyInternalKey (empty or mismatched X-Internal-Key → 401); see
		// render/builder.go. Report 12 §P0-5 flagged these as unguarded — verified
		// they are guarded in-handler, so no middleware is needed here.
		internal.POST("/build", renderHandler.TriggerBuild)
		internal.POST("/cache-purge", renderHandler.CachePurge)
		internal.GET("/caddy/on-demand-check", func(c *gin.Context) {
			if strings.TrimSpace(cfg.Caddy.OnDemandAskToken) != "" {
				if c.Query("token") != cfg.Caddy.OnDemandAskToken {
					c.JSON(http.StatusUnauthorized, gin.H{"code": 40101, "message": "invalid ask token"})
					return
				}
			}

			domain := strings.TrimSpace(c.Query("domain"))
			decision, err := caddyAskValidator.Check(c.Request.Context(), c.ClientIP(), domain)
			if err != nil {
				log.Printf("caddy ask check error: domain=%s ip=%s err=%v", domain, c.ClientIP(), err)
				c.JSON(http.StatusInternalServerError, gin.H{"code": 50001, "message": "ask validation error"})
				return
			}
			if !decision.Allowed {
				log.Printf("caddy ask denied: domain=%s ip=%s reason=%s", domain, c.ClientIP(), decision.Reason)
				c.JSON(http.StatusForbidden, gin.H{"code": 40301, "message": decision.Reason})
				return
			}

			log.Printf("caddy ask allowed: domain=%s ip=%s", domain, c.ClientIP())
			c.JSON(http.StatusOK, gin.H{"code": 0, "message": "ok"})
		})

		// Router access-check: determines if a visitor can see full (vs blur) content.
		// Called by cms-router for protected pages.
		// Contract-only input:
		//   GET /api/v1/internal/router/access-check?tenant_id=X&route_path=/posts/hello/&rule_id=route-...
		// Headers: Authorization: Bearer {visitor_token}, X-Internal-Key: {key}
		internal.GET("/router/access-check", func(c *gin.Context) {
			// 1. Validate internal key
			internalKey := strings.TrimSpace(cfg.Server.InternalKey)
			if internalKey != "" {
				if c.GetHeader("X-Internal-Key") != internalKey {
					c.JSON(http.StatusUnauthorized, gin.H{"allowed": false, "reason": "invalid internal key"})
					return
				}
			}

			// 2. Parse parameters
			tenantIDStr := c.Query("tenant_id")
			routePath := strings.TrimSpace(c.Query("route_path"))
			ruleID := strings.TrimSpace(c.Query("rule_id"))
			if tenantIDStr == "" {
				c.JSON(http.StatusBadRequest, gin.H{"allowed": false, "reason": "missing tenant_id"})
				return
			}

			var tenantID uint64
			if _, err := fmt.Sscanf(tenantIDStr, "%d", &tenantID); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"allowed": false, "reason": "invalid tenant_id"})
				return
			}

			if routePath == "" && ruleID == "" {
				c.JSON(http.StatusBadRequest, gin.H{"allowed": false, "reason": "missing route locator"})
				return
			}

			rule, ruleErr := resolveAccessRuleFromBuildOutput(db, cfg.Caddy.PublicRoot, tenantID, routePath, ruleID)
			if ruleErr != nil && !os.IsNotExist(ruleErr) {
				log.Printf("router access-check: load access rules failed tenant=%d route=%q rule=%q err=%v", tenantID, routePath, ruleID, ruleErr)
			}
			contentID := uint64(0)
			hasContentID := false
			if rule != nil && rule.ContentID > 0 {
				contentID = rule.ContentID
				hasContentID = true
			}
			ruleMode := accessRuleMode(rule)
			if accessRuleAllowsAnonymous(rule) {
				c.JSON(http.StatusOK, gin.H{"allowed": true, "reason": "public_rule"})
				return
			}

			// 3. Extract and verify visitor JWT
			authHeader := c.GetHeader("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				c.JSON(http.StatusOK, gin.H{"allowed": false, "reason": "no token"})
				return
			}
			tokenStr := strings.TrimPrefix(authHeader, "Bearer ")

			claims, err := utils.ParseAccessToken(cfg.JWT.Secret, tokenStr)
			if err != nil {
				c.JSON(http.StatusOK, gin.H{"allowed": false, "reason": "invalid token"})
				return
			}
			userID := claims.UserID
			if userID == 0 {
				c.JSON(http.StatusOK, gin.H{"allowed": false, "reason": "invalid user"})
				return
			}

			// 4. Check if user is the tenant creator (creators always see their own content)
			var creatorID uint64
			db.Raw("SELECT creator_id FROM tenants WHERE id = ? AND deleted_at IS NULL", tenantID).Scan(&creatorID)
			if creatorID > 0 && creatorID == userID {
				c.JSON(http.StatusOK, gin.H{"allowed": true, "reason": "creator"})
				return
			}

			// 5. Check admin/superadmin role
			if claims.Role == "admin" || claims.Role == "superadmin" {
				c.JSON(http.StatusOK, gin.H{"allowed": true, "reason": "admin"})
				return
			}

			// 5.1 Explicit access-rule modes that do not require subscription checks.
			switch ruleMode {
			case "login_required":
				if rule == nil || len(rule.Blocks) == 0 {
					c.JSON(http.StatusOK, gin.H{"allowed": true, "reason": "login_required"})
					return
				}
			}

			snapshot := userAccessSnapshot{}
			if rule != nil {
				if hasContentID && (rule.PageAccess.SupportsPaidOnce || len(rule.Blocks) > 0 || ruleMode == "paid_once") {
					var purchaseCount int64
					db.Raw(`
						SELECT COUNT(*) FROM content_purchases
						WHERE tenant_id = ? AND content_id = ? AND user_id = ? AND status = 'completed'
					`, tenantID, contentID, userID).Scan(&purchaseCount)
					snapshot.HasPurchase = purchaseCount > 0
				}
				if ruleMode == "subscription_required" || ruleMode == "tier_required" || ruleMode == "mixed_blocks" || len(rule.Blocks) > 0 {
					type subscriptionRow struct {
						PlanID    uint64 `gorm:"column:plan_id"`
						TierLevel uint   `gorm:"column:tier_level"`
					}
					var subscriptionRows []subscriptionRow
					db.Raw(`
						SELECT
							vs.plan_id AS plan_id,
							COALESCE(vp.tier_level, 0) AS tier_level
						FROM visitor_subscriptions vs
						LEFT JOIN visitor_plans vp ON vp.id = vs.plan_id
						WHERE vs.tenant_id = ? AND vs.user_id = ?
						  AND vs.status IN ('active','trialing','grace_period','past_due')
						  AND (vs.status IN ('grace_period','past_due') OR vs.expires_at IS NULL OR vs.expires_at > NOW())
					`, tenantID, userID).Scan(&subscriptionRows)
					snapshot.ActivePlanIDs = make(map[uint64]struct{}, len(subscriptionRows))
					for _, row := range subscriptionRows {
						snapshot.HasActiveSubscription = true
						snapshot.ActivePlanIDs[row.PlanID] = struct{}{}
						if row.TierLevel > snapshot.MaxTierLevel {
							snapshot.MaxTierLevel = row.TierLevel
						}
					}
				}
				if decision := decideAccessFromRule(rule, snapshot); decision.Handled {
					c.JSON(http.StatusOK, gin.H{"allowed": decision.Allowed, "reason": decision.Reason})
					return
				}
			}

			c.JSON(http.StatusOK, gin.H{"allowed": false, "reason": "no_access"})
		})
	}

	// Background scheduler — periodic sweeps (plan expiry, etc.). report 12 §P0-1.
	// Shares the signal context so a graceful shutdown also stops the sweeps.
	signalCtx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	sched := scheduler.New(db)
	sched.Register("downgrade_expired_plans", time.Hour, scheduler.DowngradeExpiredPlans(db))
	sched.Register("expire_visitor_subscriptions", 15*time.Minute, scheduler.ExpireVisitorSubscriptions(db))
	sched.Register("cleanup_abandoned_orders", time.Hour, scheduler.CleanupAbandonedOrders(db, 24*time.Hour))
	sched.Register("erase_deactivated_accounts", 6*time.Hour, scheduler.EraseDeactivatedAccounts(db, 30*24*time.Hour))
	// Content lifecycle sweeps: publish due scheduled articles and archive expired
	// ones, rebuilding the affected tenant so the change reaches the live site.
	enqueueBuild := func(ctx context.Context, tenantID uint64) error {
		if buildPublisher == nil {
			return nil
		}
		_, err := buildPublisher.PublishBuild(ctx, tenantID, "scheduled_publish", build.WithFullRebuild())
		return err
	}
	enqueueExpire := func(ctx context.Context, tenantID uint64) error {
		if buildPublisher == nil {
			return nil
		}
		_, err := buildPublisher.PublishBuild(ctx, tenantID, "content_expired", build.WithFullRebuild())
		return err
	}
	sched.Register("publish_scheduled_content", time.Minute, scheduler.PublishScheduledContents(db, enqueueBuild))
	sched.Register("renew_visitor_subscriptions", time.Hour, func(ctx context.Context) (int, error) {
		return walletService.RenewDueVisitorSubscriptions(ctx)
	})
	sched.Register("visitor_renewal_reminders", 6*time.Hour, func(ctx context.Context) (int, error) {
		return walletService.SendVisitorRenewalReminders(ctx)
	})
	sched.Register("newsletter_send", time.Minute, newsletterService.SendQueued)
	sched.Register("member_webhook_retry", time.Minute, memberhookService.RetryPending)
	webhookRetentionDays := 30
	if v := strings.TrimSpace(os.Getenv("WEBHOOK_DELIVERY_RETENTION_DAYS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			webhookRetentionDays = n
		}
	}
	sched.Register("member_webhook_cleanup", 6*time.Hour, func(ctx context.Context) (int, error) {
		return memberhookService.CleanupDeliveries(ctx, time.Now().AddDate(0, 0, -webhookRetentionDays))
	})
	sched.Register("expire_published_content", 10*time.Minute, scheduler.ExpirePublishedContents(db, enqueueExpire))
	if buildPublisher != nil {
		// Re-enqueue builds that failed to reach MQ (or whose prefetch failed) so a
		// transient outage does not leave published content missing from the site.
		sched.Register("retry_mq_failed_builds", time.Minute, func(ctx context.Context) (int, error) {
			return buildPublisher.RequeueMQFailed(ctx, 20)
		})
	}
	sched.Start(signalCtx)

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// Drain in-flight requests on SIGINT/SIGTERM instead of dropping connections.
	go func() {
		<-signalCtx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("[server] graceful shutdown failed: %v", err)
		}
	}()

	log.Printf("CMS server starting on %s", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server failed: %v", err)
	}
	log.Printf("[server] stopped")
}

// rechargeWebhookAdapter bridges wallet.RechargeService → subscription.RechargeProcessor
// interface, keeping the two packages decoupled.
type rechargeWebhookAdapter struct {
	rs *wallet.RechargeService
}

func (a *rechargeWebhookAdapter) HandleRechargeRefundWebhook(ctx context.Context, orderNo string) (bool, error) {
	return a.rs.HandleRechargeRefundWebhookData(ctx, orderNo)
}

func (a *rechargeWebhookAdapter) HandleRechargeWebhook(ctx context.Context, payload *subscription.PaymentWebhookPayload) (bool, error) {
	return a.rs.HandleRechargeWebhookData(ctx, wallet.WebhookPayload{
		OrderNo:     payload.OrderNo,
		TradeNo:     payload.TradeNo,
		Status:      payload.Status,
		PaidAt:      payload.PaidAt,
		AmountMinor: payload.AmountMinor,
		Currency:    payload.Currency,
	})
}
