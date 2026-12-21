package handler

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-logr/logr"
	"github.com/konfidence-project/konfidence/internal/api/apierror"
	"github.com/konfidence-project/konfidence/internal/api/config"
	"github.com/konfidence-project/konfidence/internal/api/middleware"
	"github.com/konfidence-project/konfidence/internal/api/oidc"
	"github.com/konfidence-project/konfidence/internal/api/openapi"
	"github.com/konfidence-project/konfidence/internal/api/session"
	artifactdeploymentdomain "github.com/konfidence-project/konfidence/internal/artifactdeployment"
	authdomain "github.com/konfidence-project/konfidence/internal/auth"
	landscapedomain "github.com/konfidence-project/konfidence/internal/landscape"
	projectdomain "github.com/konfidence-project/konfidence/internal/project"
	stagedomain "github.com/konfidence-project/konfidence/internal/stage"
	vectordeploymentdomain "github.com/konfidence-project/konfidence/internal/vectordeployment"
	vectorpromotiondomain "github.com/konfidence-project/konfidence/internal/vectorpromotion"
	pkgcontent "github.com/konfidence-project/konfidence/pkg/ocm/content"
	"github.com/konfidence-project/konfidence/pkg/ocm/crypto"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type authFlowHandler interface {
	LoginV1(ctx context.Context, request openapi.LoginV1RequestObject) (openapi.LoginV1ResponseObject, error)
	AuthCallbackV1(ctx context.Context, request openapi.AuthCallbackV1RequestObject) (openapi.AuthCallbackV1ResponseObject, error)
	LogoutV1(ctx context.Context, request openapi.LogoutV1RequestObject) (openapi.LogoutV1ResponseObject, error)
	GetIdentityV1(ctx context.Context, request openapi.GetIdentityV1RequestObject) (openapi.GetIdentityV1ResponseObject, error)
	PostExchangeCodeV1(ctx context.Context, request openapi.PostExchangeCodeV1RequestObject) (openapi.PostExchangeCodeV1ResponseObject, error)
}

type apiHandler struct {
	authFlowHandler
	projectHandler
	logger *slog.Logger
}

var _ openapi.StrictServerInterface = (*apiHandler)(nil)

func NewAPIHandler(ctx context.Context, logger *slog.Logger, k8sClient client.Client, oidcClient oidc.Client,
	stateStore oidc.StateStore, exchangeStore oidc.ExchangeStore, sessionStore session.Store,
	cfg config.Parsed,
) (http.Handler, error) {
	auth := newAuthHandler(logger, oidcClient, stateStore, exchangeStore, sessionStore, cfg)
	authRepo := authdomain.NewRepository(k8sClient, cfg.OIDC.JWKSCacheTTL)
	projectRepo := projectdomain.NewRepository(k8sClient)
	landscapeRepo := landscapedomain.NewRepository(k8sClient)
	stageRepo := stagedomain.NewRepository(k8sClient)
	artifactDeploymentRepo := artifactdeploymentdomain.NewRepository(k8sClient)
	vectorPromotionRepo := vectorpromotiondomain.NewRepository(k8sClient)
	vectorPromotionConfigRepo := vectorpromotiondomain.NewConfigRepository(k8sClient)
	vectorDeploymentRepo := vectordeploymentdomain.NewRepository(k8sClient)

	var authFlow authFlowHandler
	if cfg.OIDC.Enabled {
		authFlow = auth
	} else {
		authFlow = &fakeAuthHandler{
			auth:          auth,
			exchangeStore: exchangeStore,
			serverBaseURL: serverBaseURL(cfg.Server.Addr),
		}
	}

	log := logr.FromSlogHandler(logger.Handler())
	verifier, err := crypto.NewVerifierBuilder().WithLogger(log).Build()
	if err != nil {
		return nil, fmt.Errorf("build OCM verifier: %w", err)
	}

	cacheSize := envIntOr("KONFIDENCE_API_OCM_CACHE_SIZE", 500)
	tagTTL := envDurationOr("KONFIDENCE_API_OCM_CACHE_TAG_TTL", 5*time.Minute)
	maxTTL := envDurationOr("KONFIDENCE_API_OCM_CACHE_MAX_TTL", time.Hour)
	ocmCache, err := pkgcontent.NewContentCache(cacheSize, tagTTL, maxTTL)
	if err != nil {
		return nil, fmt.Errorf("build OCM content cache: %w", err)
	}

	project := newProjectHandler(projectRepo, landscapeRepo, stageRepo, artifactDeploymentRepo,
		vectorDeploymentRepo, vectorPromotionRepo, vectorPromotionConfigRepo, k8sClient, log, verifier, ocmCache)
	api := &apiHandler{
		authFlowHandler: authFlow,
		projectHandler:  *project,
		logger:          logger,
	}

	return middleware.Authenticator(logger, sessionStore, authRepo, cfg, api.handler())
}

func envIntOr(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func envDurationOr(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if parsed, err := time.ParseDuration(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func (s *apiHandler) handler() http.Handler {
	errHandler := func(w http.ResponseWriter, r *http.Request, err error) {
		if apiErr := apierror.As(err); apiErr != nil {
			if apiErr.Err != nil {
				s.logger.Error("request failed",
					"method", r.Method,
					"path", r.URL.Path,
					"code", apiErr.Code,
					"error", apiErr.Err.Error(),
				)
			}
			apierror.Write(w, apiErr)
			return
		}
		s.logger.Error("unhandled error",
			"method", r.Method,
			"path", r.URL.Path,
			"error", err.Error(),
		)
		apierror.WriteInternal(w)
	}

	apiRouter := chi.NewRouter()
	apiRouter.Mount("/api",
		openapi.Handler(openapi.NewStrictHandlerWithOptions(s, nil, openapi.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  errHandler,
			ResponseErrorHandlerFunc: errHandler,
		})))
	return apiRouter
}

// serverBaseURL converts a listen address (e.g. ":8090" or "0.0.0.0:8090") to
// an absolute localhost URL used to build redirect targets in no-auth mode.
func serverBaseURL(addr string) string {
	if !strings.Contains(addr, ":") {
		return "http://localhost"
	}
	port := addr[strings.LastIndex(addr, ":"):]
	return "http://localhost" + port
}
