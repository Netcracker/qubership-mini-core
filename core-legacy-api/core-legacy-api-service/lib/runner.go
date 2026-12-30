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
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes"
	routesrepository "github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes/repository"
	routeservice "github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes/service"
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

	registerDeclarativeAPIs(app, ctx)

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

// registerDeclarativeAPIs serves the tenant-manager read API and starts the tenant service and stream, when
// DECLARATIVE_TENANT_ENABLED is true. There is no site-management API; the tenant responses carry its route data.
func registerDeclarativeAPIs(app *fiber.App, ctx context.Context) {
	// There is no site-management API any more. Keep the old prefix from falling through to a config-server
	// application named "api", whether declarative tenant mode is on or off.
	registerRemovedSiteManagementPaths(app)

	if !configloader.GetKoanf().Bool("declarative.tenant.enabled") {
		return
	}

	tenantsFilepath := configloader.GetKoanf().MustString("declarative.tenant.file")
	tenantService := tenantservice.New(repository.New(tenantsFilepath))
	stompServer := stomp.New(tenantService)

	// This reads the tenants file once, then follows it. The first list is in place before Start returns, so a client
	// that connects right after startup is served real tenants, and every later snapshot travels from the watcher
	// through the service into the stream. A broken mount stops the process here rather than serving a tenant list the
	// file contradicts.
	if err := tenantService.Start(ctx); err != nil {
		logger.Errorf("Cannot start the tenant service: %v", err)
		panic(err)
	}

	routeService := routeservice.New(
		routesrepository.New(tenantsFilepath, routes.CommonFilePath()),
		routes.Protocol(),
	)
	tenantController := controller.New(tenantService, routeService)

	api := app.Group("/api/v4/tenant-manager")
	api.Get("/manage/tenants", tenantController.GetTenants)
	api.Get("/manage/tenants/:objectId", tenantController.GetTenantByExternalID)
	api.Get("/registration/tenants", tenantController.FindTenantIDByDNS)
	api.Get("/registration/tenants/:id/name", tenantController.GetTenantNameByExternalID)

	// The clients append "<server>/<session>/websocket" to the URL they are given, so the bare path and its children
	// are both served. A SockJS client asks for /info before it opens the socket; that path comes first, because Fiber
	// matches in registration order and the wildcard would answer it as a failed upgrade.
	api.Get("/watch/info", stompServer.Info)
	api.Get("/watch", stompServer.Handle)
	api.Get("/watch/*", stompServer.Handle)
}

func registerRemovedSiteManagementPaths(app *fiber.App) {
	notProvided := func(c *fiber.Ctx) error {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "This site-management endpoint is not provided"})
	}
	app.All("/api/v1", notProvided)
	app.All("/api/v1/*", notProvided)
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
