package config

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/model"

	"github.com/gofiber/fiber/v2"
)

type ConfigService interface {
	FindAll(ctx context.Context) ([]model.ConfigProfile, error)
	FindByApplicationAndProfile(ctx context.Context, serviceName string, profile string) (model.ConfigProfile, error)
	AddProperties(ctx context.Context, application string, profile string, properties map[string]string) error
	DeleteProfile(ctx context.Context, application string, profile string) error
	DeleteProperties(ctx context.Context, application string, profile string, propertiesToDelete []string) error
}

type ConfigController struct {
	sv     ConfigService
	logger logging.Logger
}

func NewConfigPropertiesController(configService ConfigService) *ConfigController {
	return &ConfigController{configService, logging.GetLogger("ConfigController")}
}

// GetApplicationsAndProfiles godoc
// @Summary Get applications list
// @Description Returns list of configured applications with their profiles
// @Tags Config Properties
// @Produce application/json
// @Success 200 {array} model.ApplicationWithProfiles "Returned successfully list of configured applications with their profiles"
// @Failure 500 {object} map[string]string
// @Router /applications [get]
func (ctrl *ConfigController) GetApplicationsAndProfiles(c *fiber.Ctx) error {
	ctx := c.UserContext()
	ctrl.logger.DebugC(ctx, "Getting applications")

	configProfiles, err := ctrl.sv.FindAll(ctx)
	if err != nil {
		return LogError(ctrl.logger, ctx, "failed to get applications: %w", err)
	}

	result := toApplicationResponses(groupProfilesByApplication(configProfiles))
	ctrl.logger.DebugC(ctx, "Found %d applications", len(result))

	return ResponseOk(c, result)
}

// FindOne godoc
// @Tags Config Properties
// @Param application path string true "application"
// @Param profile path string true "comma-separated profiles"
// @Param label path string true "label"
// @Produce application/json
// @Success 200 {object} model.Environment
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /{application}/{profile} [get]
// @Router /{application}/{profile}/{label} [get]
func (ctrl *ConfigController) FindOne(c *fiber.Ctx) error {
	ctx := c.UserContext()

	application := replaceSlashPlaceholder(GetFiberParam(c, "application"))
	profiles := GetFiberParam(c, "profile")
	label := optional(replaceSlashPlaceholder(GetFiberParam(c, "label")), "")
	activeProfiles, err := parseProfiles(profiles)
	if err != nil {
		return LogError(ctrl.logger, ctx, "invalid profiles for application=%s: %w", application, err)
	}

	ctrl.logger.DebugC(ctx, "Finding config for application=%s, profiles=%s", application, activeProfiles)

	properties, err := ctrl.loadMergedProperties(ctx, application, activeProfiles)
	if err != nil {
		return LogError(ctrl.logger, ctx, "failed to load merged properties for application=%s profiles=%v: %w", application, activeProfiles, err)
	}

	environment := buildEnvironment(
		application,
		[]string{profiles},
		label,
		properties,
	)
	return ResponseOk(c, environment)
}

// FindOneJSON godoc
// @Tags Config Properties
// @Param name path string true "name"
// @Param profiles path string true "profiles"
// @Param label path string true "label"
// @Param resolvePlaceholders query boolean false " " default(true)
// @Produce text/plain
// @Success 200 {string} string
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /{name}-{profiles}.json [get]
// @Router /{label}/{name}-{profiles}.json [get]
func (ctrl *ConfigController) FindOneJSON(c *fiber.Ctx) error {
	req, err := ctrl.loadRequestedProperties(c, "JSON")
	if err != nil {
		return err
	}
	return ResponseOk(c, buildNestedProperties(req.properties))
}

// FindOneProperties godoc
// @Tags Config Properties
// @Param name path string true "application"
// @Param profiles path string true "profiles"
// @Param label path string true "label"
// @Param resolvePlaceholders query boolean false " " default(true)
// @Produce text/plain
// @Success 200 {string} string
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /{name}-{profiles}.properties [get]
// @Router /{label}/{name}-{profiles}.properties [get]
func (ctrl *ConfigController) FindOneProperties(c *fiber.Ctx) error {
	req, err := ctrl.loadRequestedProperties(c, "properties-format")
	if err != nil {
		return err
	}
	return RespondWithProperties(c, http.StatusOK, buildPropertiesText(req.properties))
}

// FindOneYaml godoc
// @Description Returns YAML formatted configuration for application and profiles
// @Tags Config Properties
// @Param name path string true "application"
// @Param profiles path string true "profiles"
// @Param label path string true "label"
// @Param resolvePlaceholders query boolean false " " default(true)
// @Produce text/plain
// @Success 200 {string} string
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /{name}-{profiles}.yml [get]
// @Router /{label}/{name}-{profiles}.yml [get]
// @Router /{name}-{profiles}.yaml [get]
// @Router /{label}/{name}-{profiles}.yaml [get]
func (ctrl *ConfigController) FindOneYaml(c *fiber.Ctx) error {
	req, err := ctrl.loadRequestedProperties(c, "YAML")
	if err != nil {
		return err
	}

	nested := buildNestedProperties(req.properties)

	yamlBytes, err := marshalWithSingleQuotes(nested)
	if err != nil {
		return LogError(ctrl.logger, c.Context(), "failed to marshal YAML for application=%s profiles=%v: %w", req.application, req.profiles, err)
	}
	return RespondWithBytes(c, http.StatusOK, yamlBytes)
}

type requestedProperties struct {
	application string
	profiles    []string
	properties  map[string]model.ConfigProperty
}

// loadRequestedProperties loads the merged properties for the nameAndProfiles path parameter
// and resolves placeholders unless the request sets resolvePlaceholders=false.
func (ctrl *ConfigController) loadRequestedProperties(c *fiber.Ctx, format string) (requestedProperties, error) {
	ctx := c.UserContext()
	nameAndProfiles := GetFiberParam(c, "nameAndProfiles")
	application, profiles, err := splitApplicationAndProfiles(nameAndProfiles)
	if err != nil {
		return requestedProperties{}, LogError(ctrl.logger, ctx, "invalid name and profiles %q: %w", nameAndProfiles, ErrNotFound)
	}
	application = replaceSlashPlaceholder(application)
	activeProfiles, err := parseProfiles(profiles)
	if err != nil {
		return requestedProperties{}, LogError(ctrl.logger, ctx, "invalid profiles for application=%s: %w", application, err)
	}
	resolvePlaceholders := c.QueryBool("resolvePlaceholders", true)

	ctrl.logger.DebugC(ctx, "Finding %s config for application=%s, profiles=%s", format, application, activeProfiles)

	properties, err := ctrl.loadMergedProperties(ctx, application, activeProfiles)
	if err != nil {
		return requestedProperties{}, LogError(ctrl.logger, ctx, "failed to load merged properties for application=%s profiles=%v: %w", application, activeProfiles, err)
	}

	if resolvePlaceholders {
		err = resolveProperties(properties)
		if err != nil {
			return requestedProperties{}, LogError(ctrl.logger, ctx, "failed to resolve properties for application=%s profiles=%v: %w", application, activeProfiles, ErrBadRequest)
		}
	}
	return requestedProperties{application, activeProfiles, properties}, nil
}

// merges properties from global,default profile with properties from specified application,profile
func (ctrl *ConfigController) loadMergedProperties(
	ctx context.Context,
	application string,
	activeProfiles []string,
) (map[string]model.ConfigProperty, error) {

	merged := make(map[string]model.ConfigProperty)

	globalProfile, err := ctrl.sv.FindByApplicationAndProfile(
		ctx,
		consulGlobalApplicationName,
		defaultProfileName,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to find global default profile: %w", err)
	}

	mergeConfigProperties(merged, globalProfile.GetPropertiesAsMap())

	for _, profile := range activeProfiles {
		configProfile, err := ctrl.sv.FindByApplicationAndProfile(ctx, application, profile)
		if err != nil {
			return nil, fmt.Errorf("failed to find application=%s profile=%s: %w", application, profile, err)
		}
		mergeConfigProperties(merged, configProfile.GetPropertiesAsMap())
	}
	return merged, nil
}

// AddProperties godoc
// @Summary Add new property
// @Description Adds new property for defined application and profile. If property is already existed then replace it with new one.
// @Tags Config Properties
// @Param application path string true "application"
// @Param profile path string true "profile"
// @Accept application/json
// @Param properties body object true "JSON mapping key string to value string"
// @Success 201 {string} string
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /{application}/{profile} [post]
// @Router /{application}/{profile} [put]
func (ctrl *ConfigController) AddProperties(c *fiber.Ctx) error {
	ctx := c.UserContext()

	application := GetFiberParam(c, "application")
	profile := GetFiberParam(c, "profile")

	rawProperties := make(map[string]json.RawMessage)
	ctrl.logger.InfoC(ctx, "Adding properties for application=%s, profile=%s", application, profile)
	if err := parseJSONBody(c, &rawProperties); err != nil {
		return LogError(ctrl.logger, ctx, "failed to parse request body for application=%s profile=%s: %w", application, profile, ErrBadRequest)
	}
	newProperties, err := propertyValuesAsText(rawProperties)
	if err != nil {
		return LogError(ctrl.logger, ctx, "invalid property value for application=%s profile=%s: %v: %w", application, profile, err, ErrBadRequest)
	}
	if err := validatePropertyKeys(newProperties); err != nil {
		return LogError(ctrl.logger, ctx, "invalid property keys for application=%s profile=%s: %w", application, profile, err)
	}
	err = ctrl.sv.AddProperties(ctx, application, profile, newProperties)
	if err != nil {
		return LogError(ctrl.logger, ctx, "failed to add properties for application=%s profile=%s: %w", application, profile, err)
	}
	ctrl.logger.InfoC(ctx, "Added %d properties for application=%s, profile=%s", len(newProperties), application, profile)
	return ResponseCreated(c)

}

// DeleteProperties godoc
// @Summary Delete properties
// @Description Deletes properties for defined application and profile. If properties was not specified would delete all of them.
// @Tags Config Properties
// @Param application path string true "application"
// @Param profile path string true "profile"
// @Accept application/json
// @Param properties body []string false "JSON list with names of properties"
// @Success 200 "Properties successfully deleted"
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /{application}/{profile}/properties-delete [post]
func (ctrl *ConfigController) DeleteProperties(c *fiber.Ctx) error {
	ctx := c.UserContext()

	application := GetFiberParam(c, "application")
	profile := GetFiberParam(c, "profile")
	var properties []string
	if len(c.Body()) > 0 {
		if err := parseJSONBody(c, &properties); err != nil {
			return LogError(ctrl.logger, ctx, "failed to parse request body for application=%s profile=%s: %w", application, profile, ErrBadRequest)
		}
	}
	var err error
	if properties != nil {
		ctrl.logger.InfoC(ctx, "Deleting %d properties for application=%s, profile=%s", len(properties), application, profile)
		err = ctrl.sv.DeleteProperties(ctx, application, profile, properties)

	} else {
		ctrl.logger.InfoC(ctx, "Deleting entire profile for application=%s, profile=%s", application, profile)
		err = ctrl.sv.DeleteProfile(ctx, application, profile)

	}
	if err != nil {
		return LogError(ctrl.logger, ctx, "failed to delete properties/profile for application=%s profile=%s: %w", application, profile, err)
	}
	ctrl.logger.InfoC(ctx, "Delete succeeded for application=%s, profile=%s", application, profile)
	return ResponseOk(c, nil)
}
