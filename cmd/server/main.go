package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"cms/internal/admin"
	"cms/internal/audit"
	"cms/internal/auth"
	"cms/internal/block"
	"cms/internal/build"
	"cms/internal/caddy"
	"cms/internal/comment"
	appconfig "cms/internal/config"
	"cms/internal/content"
	"cms/internal/creator"
	"cms/internal/importer"
	"cms/internal/media"
	"cms/internal/moderation"
	"cms/internal/payment"
	"cms/internal/plangate"
	"cms/internal/reaction"
	"cms/internal/render"
	"cms/internal/siteconfig"
	"cms/internal/subscription"
	"cms/internal/taxonomy"
	tmpl "cms/internal/template"
	"cms/internal/tenant"
	"cms/internal/user"
	"cms/pkg/middleware"
	"cms/pkg/mq"
	"cms/pkg/storage"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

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
	db, err := gorm.Open(mysql.Open(cfg.Database.DSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect database: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.Database.ConnMaxLifetime)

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
	commentService := comment.NewCommentService(commentRepo, &cfg.Comment)
	reactionService := reaction.NewReactionService(reactionRepo, db)
	webhookSecret := os.Getenv("PAYMENT_WEBHOOK_SECRET")
	paymentRegistry := payment.NewRegistry(db)
	if cfg.Payment.Stripe.SecretKey != "" {
		paymentRegistry.SetPlatformGateway(payment.NewStripeGateway(cfg.Payment.Stripe.SecretKey, cfg.Payment.Stripe.WebhookSecret))
	}
	if cfg.Payment.PayPal.ClientID != "" && cfg.Payment.PayPal.ClientSecret != "" {
		paymentRegistry.SetPlatformGateway(payment.NewPayPalGateway(cfg.Payment.PayPal.ClientID, cfg.Payment.PayPal.ClientSecret, cfg.Payment.PayPal.Sandbox, cfg.Payment.PayPal.WebhookID))
	}
	if cfg.Payment.X402.RecipientAddress != "" {
		paymentRegistry.SetPlatformGateway(payment.NewX402Gateway(payment.X402Config{
			RecipientAddress: cfg.Payment.X402.RecipientAddress,
			Chain:            cfg.Payment.X402.Chain,
			FacilitatorURL:   cfg.Payment.X402.FacilitatorURL,
			VerifyEndpoint:   cfg.Payment.X402.VerifyEndpoint,
		}))
	}
	subscriptionService := subscription.NewService(db, webhookSecret, paymentRegistry)
	auditService := audit.NewService(db)
	siteConfigService := siteconfig.NewService(db)
	moderationResolver := moderation.NewResolver(db, siteConfigService)
	featureGate := plangate.NewGate(db)
	tenantService := tenant.NewService(db)

	// Init Caddy manager for custom domain SSL provisioning
	staticBindings := make([]caddy.DomainBinding, 0, len(cfg.Caddy.StaticBindings))
	for _, b := range cfg.Caddy.StaticBindings {
		staticBindings = append(staticBindings, caddy.DomainBinding{
			Domain:     b.Domain,
			TenantSlug: b.TenantSlug,
		})
	}
	caddyCfg := caddy.Config{
		AdminAPI:            cfg.Caddy.AdminAPI,
		BackendAddr:         cfg.Caddy.BackendAddr,
		FrontendAddr:        cfg.Caddy.FrontendAddr,
		PublicRoot:          cfg.Caddy.PublicRoot,
		StaticBindings:      staticBindings,
		PlatformDomain:      cfg.Server.PlatformDomain,
		Enabled:             cfg.Caddy.Enabled,
		OnDemandEnabled:     cfg.Caddy.OnDemandEnabled,
		OnDemandAskURL:      cfg.Caddy.OnDemandAskURL,
		OnDemandAskToken:    cfg.Caddy.OnDemandAskToken,
		OnDemandRateLimit:   cfg.Caddy.OnDemandRateLimit,
		OnDemandAllowedIPs:  cfg.Caddy.OnDemandAllowedIPs,
		OnDemandAllowSuffix: cfg.Caddy.OnDemandAllowSuffix,
	}
	caddyManager := caddy.NewManager(caddyCfg)
	caddyAskValidator := caddy.NewAskValidator(db, caddyCfg)
	// Sync existing verified domains on startup
	if cfg.Caddy.Enabled {
		syncOnce := func(reason string) bool {
			dynamicBindings, collectErr := collectCaddyDynamicBindings(db, cfg.Server.PlatformDomain)
			if collectErr != nil {
				log.Printf("WARNING: failed to collect Caddy dynamic bindings (%s): %v", reason, collectErr)
				if fallbackErr := caddyManager.SyncDomains(nil); fallbackErr != nil {
					log.Printf("ERROR: failed to apply Caddy static-only fallback (%s, collect error): %v", reason, fallbackErr)
					return false
				}
				log.Printf("Caddy: static-only fallback applied (%s, collect error)", reason)
				return true
			}
			return syncCaddyWithFallback(caddyManager, dynamicBindings, reason)
		}

		backoff := time.Second
		synced := false
		for attempt := 1; attempt <= 5; attempt++ {
			if syncOnce(fmt.Sprintf("startup-attempt-%d", attempt)) {
				synced = true
				break
			}
			time.Sleep(backoff)
			if backoff < 15*time.Second {
				backoff *= 2
			}
		}
		if !synced {
			log.Printf("ERROR: failed to push any Caddy config after startup retries")
		}

		go func() {
			ticker := time.NewTicker(45 * time.Second)
			defer ticker.Stop()
			for range ticker.C {
				syncOnce("periodic-reconcile")
			}
		}()
	}
	contentService.SetModerator(moderationResolver)
	commentService.SetModerator(moderationResolver)

	// SSG config (needed by content/creator handlers for build triggers)
	ssgConfig := &render.SSGConfig{
		EngineType:  cfg.Template.Engine,
		ThemesDir:   cfg.Template.ThemesDir,
		ActiveTheme: cfg.Template.Theme,
		OutputDir:   cfg.Template.OutputDir,
		BaseURL:     cfg.Template.BaseURL,
		ContentDir:  cfg.ContentFile.BasePath,
		PerPage:     cfg.Template.PerPage,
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

	// Init handlers
	authHandler := auth.NewAuthHandler(authService)
	userHandler := user.NewUserHandler(userService)
	contentHandler := content.NewContentHandler(db, buildPublisher)
	markdownHandler := block.NewMarkdownHandler(markdownService)
	mediaHandler := media.NewMediaHandler(mediaService, tenantService)
	taxonomyHandler := taxonomy.NewTaxonomyHandler(taxonomyService, tenantService)
	commentHandler := comment.NewCommentHandler(commentService)
	reactionHandler := reaction.NewReactionHandler(reactionService)
	subscriptionHandler := subscription.NewHandler(subscriptionService, paymentRegistry)
	renderHandler := render.NewRenderHandler(os.Getenv("INTERNAL_KEY"), db, ssgConfig)
	themeManager := tmpl.NewThemeManager(cfg.Template.ThemesDir, cfg.Template.Theme)
	themeHandler := tmpl.NewThemeHandler(themeManager)
	auditHandler := audit.NewHandler(auditService)
	siteConfigHandler := siteconfig.NewHandler(siteConfigService)
	adminDashHandler := admin.NewAdminHandler(db)

	// Build system (API endpoints + webhook)
	buildHandler := build.NewHandler(db, buildPublisher, cfg.Template.OutputDir)
	webhookHandler := build.NewWebhookHandler(db, buildPublisher)

	// Creator system
	creatorService := creator.NewCreatorService(db)
	creatorHandler := creator.NewCreatorHandler(creatorService, contentService, markdownService, db, buildPublisher)
	importService := importer.NewService(db, tenantService, buildPublisher, "./storage/imports")
	importHandler := importer.NewHandler(importService)

	// Tenant / sub-site system
	tenantHandler := tenant.NewHandler(tenantService, db, cfg.Template.ThemesDir, cfg.Server.PlatformDomain, markdownService, buildPublisher, featureGate, caddyManager)

	// Setup Gin
	if cfg.Server.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()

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

	// Admin group
	adminGroup := v1.Group("/admin")
	adminGroup.Use(middleware.Auth(cfg.JWT.Secret))

	// Creator group (creator, editor, admin, super_admin)
	creatorGroup := v1.Group("/creator")
	creatorGroup.Use(middleware.Auth(cfg.JWT.Secret))
	creatorGroup.Use(middleware.RequireCreator())

	// Register routes via each handler's RegisterRoutes
	authHandler.RegisterRoutes(v1, cfg.JWT.Secret)
	userHandler.RegisterRoutes(authedGroup, publicGroup)
	contentHandler.RegisterRoutes(adminGroup, publicGroup)
	markdownHandler.RegisterRoutes(adminGroup, publicGroup)
	mediaHandler.RegisterRoutes(authedGroup, publicGroup)
	taxonomyHandler.RegisterPublicRoutes(publicGroup)
	taxonomyHandler.RegisterAdminRoutes(adminGroup)
	taxonomyHandler.RegisterCreatorRoutes(creatorGroup)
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
	webhookHandler.RegisterRoutes(publicGroup)
	tenantHandler.RegisterRoutes(creatorGroup, publicGroup, adminGroup, authedGroup)

	// Internal routes (no auth, uses internal key)
	internal := v1.Group("/internal")
	{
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
	}

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	log.Printf("CMS server starting on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
