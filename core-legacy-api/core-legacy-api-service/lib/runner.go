package lib

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/gofiber/fiber/v2"
	"github.com/netcracker/qubership-core-lib-go-actuator-common/v2/health"
	"github.com/netcracker/qubership-core-lib-go-actuator-common/v2/tracing"
	fiberserver "github.com/netcracker/qubership-core-lib-go-fiber-server-utils/v2"
	"github.com/netcracker/qubership-core-lib-go-fiber-server-utils/v2/server"
	"github.com/netcracker/qubership-core-lib-go-rest-utils/v2/consul-propertysource"
	"github.com/netcracker/qubership-core-lib-go-rest-utils/v2/podsecrets-propertysource"
	"github.com/netcracker/qubership-core-lib-go/v3/configloader"
	"github.com/netcracker/qubership-core-lib-go/v3/context-propagation/baseproviders"
	"github.com/netcracker/qubership-core-lib-go/v3/context-propagation/ctxmanager"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/config"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/docs"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/controller"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/repository"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/stomp"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/tenantservice"
)

var (
	ctx, globalCancel = context.WithCancel(
		context.WithValue(
			context.Background(), "requestId", "",
		),
	)
	logger        = logging.GetLogger("Server")
	shutdownHooks []func()
)

func RunService() {
	ctxmanager.Register(baseproviders.Get())
	consulPS := consul.NewLoggingPropertySource()
	sources := configloader.BasePropertySources()
	sources = podsecrets.AddPodSecretsPropertySource(sources)
	configloader.InitWithSourcesArray(append(sources, consulPS))

	consul.StartWatchingForPropertiesWithRetry(ctx, consulPS, func(event interface{}, err error) {})

	consulService, err := config.InitConsulConfiguration(ctx)
	if err != nil {
		logger.Errorf("Couldn't initialize Consul: %s", err.Error())
		panic(err)
	}

	healthService, err := health.NewHealthService()
	if err != nil {
		logger.Error("Couldn't create healthService")
		panic(err)
	}
	readinessService, err := health.NewHealthService()
	if err != nil {
		logger.Error("Couldn't create readinessService")
		panic(err)
	}

	app, err := fiberserver.New(fiber.Config{
		Network:      fiber.NetworkTCP,
		ErrorHandler: config.FiberErrorHandler,
	}).
		WithPrometheus("/prometheus").
		WithTracer(tracing.NewZipkinTracer()).
		WithApiVersion().
		ProcessWithContext(ctx)

	if err != nil {
		logger.Errorf("Error while create app because: %s", err.Error())
		panic(err)
	}
	app.Use(func(c *fiber.Ctx) error {
		requestHeaders := map[string]interface{}{}
		for key, value := range c.Request().Header.All() {
			requestHeaders[string(key)] = string(value)
		}
		var ctx = c.UserContext()
		ctx = ctxmanager.InitContext(ctx, requestHeaders)

		c.SetUserContext(ctx)
		return c.Next()
	})

	readinessService.AddCheck("ConsulCheck", consulService.HealthCheck)
	registerProbeEndpoints(app, healthService, readinessService)

	if configloader.GetKoanf().Bool("declarative.tenant.enabled") {
		tenantsFilepath := configloader.GetKoanf().MustString("declarative.tenant.file")
		tenantService := tenantservice.New(repository.New(tenantsFilepath))
		stompServer := stomp.New(tenantService)

		// This reads the tenants file once, then follows it. The first list is in place before Start returns, so a
		// client that connects right after startup is served real tenants, and every later snapshot travels from the
		// watcher through the store into the stream. A broken mount must not serve a tenant list the file
		// contradicts, but it must not stop the process either: only tenant-manager answers 500, everything else the
		// service serves stays up.
		var tenantStartErr error
		if err := tenantService.Start(ctx); err != nil {
			logger.Errorf("Cannot start the tenant store, tenant-manager will answer 500: %v", err)
			tenantStartErr = err
		}

		tenantController := controller.New(tenantService)

		api := app.Group("/api/v4/tenant-manager", tenantGuard(tenantStartErr))
		api.Get("/manage/tenants", tenantController.GetTenants)
		api.Get("/manage/tenants/:objectId", tenantController.GetTenantByExternalID)
		api.Get("/registration/tenants", tenantController.FindTenantIDByDNS)
		api.Get("/registration/tenants/:id/name", tenantController.GetTenantNameByExternalID)
		api.Post("/tenants/default/sync", tenantController.SyncDefault)

		// The clients append "<server>/<session>/websocket" to the URL they are given, so the bare path and its
		// children are both served. A SockJS client asks for /info before it opens the socket; that path comes first,
		// because Fiber matches in registration order and the wildcard would answer it as a failed upgrade.
		api.Get("/watch/info", stompServer.Info)
		api.Get("/watch", stompServer.Handle)
		api.Get("/watch/*", stompServer.Handle)
	}

	configController := config.NewConfigPropertiesController(consulService)
	// swagger
	app.Get("/swagger-ui/swagger.json", func(ctx *fiber.Ctx) error {
		ctx.Set("Content-Type", "application/json")
		return ctx.Status(http.StatusOK).SendString(docs.SwaggerInfo.ReadDoc())
	})
	app.Get("/applications", configController.GetApplicationsAndProfiles)
	app.Get("/:label/:nameAndProfiles.json", configController.FindOneJSON)
	app.Get("/:label/:nameAndProfiles.properties", configController.FindOneProperties)
	app.Get("/:label/:nameAndProfiles.yaml", configController.FindOneYaml)
	app.Get("/:label/:nameAndProfiles.yml", configController.FindOneYaml)

	app.Get("/:nameAndProfiles.json", configController.FindOneJSON)
	app.Get("/:nameAndProfiles.properties", configController.FindOneProperties)
	app.Get("/:nameAndProfiles.yaml", configController.FindOneYaml)
	app.Get("/:nameAndProfiles.yml", configController.FindOneYaml)

	app.Get("/:application/:profile", configController.FindOne)
	app.Get("/:application/:profile/:label", configController.FindOne)
	app.Post("/:application/:profile", configController.AddProperties)
	app.Put("/:application/:profile", configController.AddProperties)
	app.Post("/:application/:profile/properties-delete", configController.DeleteProperties)
	shutdownHooks = append(shutdownHooks, func() {
		logger.Info("Shutdown fiber server")
		if err := app.Shutdown(); err != nil {
			logger.ErrorC(ctx, "Error during server shutdown: %v", err)
		}
		logger.Info("Execute global cancel")
		globalCancel()
	})

	registerShutdownHooks()

	server.StartServer(app, "http.server.bind")
}

// tenantGuard is the middleware of the /api/v4/tenant-manager group. When the tenant store failed to start
// (tenantStartErr is not nil) every tenant-manager path answers 500 with the service's standard error body, while the
// rest of the service keeps working.
func tenantGuard(tenantStartErr error) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if tenantStartErr != nil {
			return config.ErrInternalServerError
		}
		return c.Next()
	}
}

func registerShutdownHooks() {
	go func() {
		sigint := make(chan os.Signal, 1)

		// interrupt signal sent from terminal
		signal.Notify(sigint, os.Interrupt)
		// sigterm signal sent from kubernetes
		signal.Notify(sigint, syscall.SIGTERM)

		logger.Info("OS signal '%s' received, starting shutdown", (<-sigint).String())

		for _, hook := range shutdownHooks {
			hook()
		}
	}()
}

func registerProbeEndpoints(app *fiber.App, healthService, readinessService health.HealthService) {
	healthEndpoint := createProbeEndpoint(healthService)
	readinessEndpoint := createProbeEndpoint(readinessService)
	app.Get("/health", healthEndpoint)
	app.Get("/health/liveness", healthEndpoint)
	app.Get("/readiness", readinessEndpoint)
	app.Get("/health/readiness", readinessEndpoint)
}

func createProbeEndpoint(service health.HealthService) fiber.Handler {
	service.Start()
	return func(c *fiber.Ctx) error {
		result := service.GetHealth()
		if result == nil {
			return c.Status(http.StatusServiceUnavailable).JSON(map[string]interface{}{"status": "DOWN"})
		}
		return c.Status(result.GetStatusCode()).JSON(result.GetHealthMap())
	}
}
