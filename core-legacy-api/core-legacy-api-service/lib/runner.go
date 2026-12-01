package lib

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/gofiber/fiber/v3"
	"github.com/netcracker/qubership-core-lib-go-actuator-common/v2/health"
	"github.com/netcracker/qubership-core-lib-go-actuator-common/v2/tracing"
	fiberserver "github.com/netcracker/qubership-core-lib-go-fiber-server-utils/v3"
	"github.com/netcracker/qubership-core-lib-go-fiber-server-utils/v3/server"
	"github.com/netcracker/qubership-core-lib-go-rest-utils/v2/consul-propertysource"
	"github.com/netcracker/qubership-core-lib-go-rest-utils/v2/podsecrets-propertysource"
	"github.com/netcracker/qubership-core-lib-go/v3/configloader"
	"github.com/netcracker/qubership-core-lib-go/v3/context-propagation/baseproviders"
	"github.com/netcracker/qubership-core-lib-go/v3/context-propagation/ctxmanager"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/config"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/docs"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/site"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant"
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
	app.Use(func(c fiber.Ctx) error {
		requestHeaders := map[string]interface{}{}
		for key, value := range c.Request().Header.All() {
			requestHeaders[string(key)] = string(value)
		}
		var ctx = c.Context()
		ctx = ctxmanager.InitContext(ctx, requestHeaders)

		c.SetContext(ctx)
		return c.Next()
	})

	readinessService.AddCheck("ConsulCheck", consulService.HealthCheck)
	registerProbeEndpoints(app, healthService, readinessService)

	registerDeclarativeTenantAPIs(app)

	configController := config.NewConfigPropertiesController(consulService)
	// swagger
	app.Get("/swagger-ui/swagger.json", func(ctx fiber.Ctx) error {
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

	server.StartServer(app, "http.server.bind", fiber.ListenConfig{ListenerNetwork: fiber.NetworkTCP})
}

// declarativeTenantEnabled reports whether tenants are declared at deploy time. Only then do this service's tenant-manager
// and site-management APIs exist; otherwise the tenant-manager and site-management microservices serve them.
func declarativeTenantEnabled() bool {
	return strings.EqualFold(configloader.GetOrDefaultString("declarative.tenant.enabled", "false"), "true")
}

// registerDeclarativeTenantAPIs adds the tenant-manager and site-management read APIs, and starts the tenants file
// watcher they share, when DECLARATIVE_TENANT_ENABLED is true. With the flag off nothing is registered and no file is read.
func registerDeclarativeTenantAPIs(app *fiber.App) {
	if !declarativeTenantEnabled() {
		logger.Info("DECLARATIVE_TENANT_ENABLED is not true: the tenant-manager and site-management APIs are off")
		return
	}
	tenantStore := newTenantStore(ctx)
	registerTenantEndpoints(app, tenantStore)
	registerSiteEndpoints(app, tenantStore)
}

// newTenantStore loads the tenants file and keeps it current until the service shuts down. The file is optional: without
// it the service serves an empty tenant list, and a later change to the mount is picked up like any other.
func newTenantStore(ctx context.Context) *tenant.Store {
	path := tenant.FilePath()
	store := tenant.NewStore(path)
	if _, err := store.Reload(); err != nil {
		logger.Warnf("Starting with an empty tenant list, cannot load %s: %v", path, err)
	}

	watchCtx, stopWatching := context.WithCancel(ctx)
	go store.Watch(watchCtx, tenant.ReloadInterval())
	shutdownHooks = append(shutdownHooks, func() {
		logger.Info("Stop the tenants file watcher")
		stopWatching()
	})

	return store
}

func registerTenantEndpoints(app *fiber.App, store *tenant.Store) {
	tenantController := tenant.NewController(store)
	app.Get("/api/v4/tenant-manager/manage/tenants", tenantController.GetTenants)
	app.Get("/api/v4/tenant-manager/manage/tenants/:objectId", tenantController.GetTenantByExternalID)
	app.Get("/api/v4/tenant-manager/registration/tenants", tenantController.FindTenantIDByDNS)
}

// registerSiteEndpoints adds the read-only site-management API. It reads tenants from the same store as the tenant
// endpoints and routes from the routes file, which is optional like the tenants file.
func registerSiteEndpoints(app *fiber.App, tenants tenant.SnapshotSource) {
	site.NewController(site.FilePath(), site.Protocol(), tenants).Register(app)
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
	return func(c fiber.Ctx) error {
		result := service.GetHealth()
		if result == nil {
			return c.Status(http.StatusServiceUnavailable).JSON(map[string]interface{}{"status": "DOWN"}, fiber.MIMEApplicationJSON)
		}
		return c.Status(result.GetStatusCode()).JSON(result.GetHealthMap(), fiber.MIMEApplicationJSON)
	}
}
