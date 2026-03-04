package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"

	generated "github.com/example/marketplace/catalog-service/internal/api/generated"
)

type HealthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version,omitempty"`
	TimeUTC string `json:"time_utc"`
}

type catalogHandler struct {
	store *productStore
}

func main() {
	port := getenv("PORT", "8080")
	version := getenv("VERSION", "dev")
	databaseURL := getenv("DATABASE_URL", "postgres://marketplace:marketplace@catalog-db:5432/marketplace?sslmode=disable")

	db, err := openDB(databaseURL)
	if err != nil {
		log.Fatalf("database init error: %v", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			log.Printf("database close error: %v", closeErr)
		}
	}()

	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.HTTPErrorHandler = apiErrorHandler
	e.Use(requestLoggingMiddleware)

	e.GET("/health", func(c echo.Context) error {
		return c.JSON(http.StatusOK, HealthResponse{
			Status:  "ok",
			Version: version,
			TimeUTC: time.Now().UTC().Format(time.RFC3339),
		})
	})

	e.GET("/", func(c echo.Context) error {
		return c.String(http.StatusOK, "catalog-service: up\n")
	})

	generated.RegisterHandlers(e, newCatalogHandler(newProductStore(db)))

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           e,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("catalog-service listening on :%s", port)
		if err := e.StartServer(srv); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := e.Shutdown(ctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
	log.Printf("catalog-service stopped")
}

func newCatalogHandler(store *productStore) *catalogHandler {
	return &catalogHandler{
		store: store,
	}
}

func (h *catalogHandler) ListProducts(ctx echo.Context, params generated.ListProductsParams) error {
	if err := validateListProducts(params); err != nil {
		return err
	}

	page := int32(0)
	if params.Page != nil && *params.Page >= 0 {
		page = *params.Page
	}

	size := int32(20)
	if params.Size != nil && *params.Size > 0 {
		size = *params.Size
	}

	response, err := h.store.List(ctx.Request().Context(), page, size, params.Status, params.Category)
	if err != nil {
		return err
	}

	return ctx.JSON(http.StatusOK, response)
}

func (h *catalogHandler) CreateProduct(ctx echo.Context) error {
	var req generated.CreateProductJSONRequestBody
	if err := ctx.Bind(&req); err != nil {
		return newInvalidBodyError()
	}

	if err := validateCreateProduct(req); err != nil {
		return err
	}

	product, err := h.store.Create(ctx.Request().Context(), req)
	if err != nil {
		return err
	}

	return ctx.JSON(http.StatusCreated, product)
}

func (h *catalogHandler) ArchiveProduct(ctx echo.Context, id generated.ProductId) error {
	product, err := h.store.Archive(ctx.Request().Context(), id)
	if err != nil {
		if errors.Is(err, errProductNotFound) {
			return newProductNotFoundError(id.String())
		}
		return err
	}

	return ctx.JSON(http.StatusOK, product)
}

func (h *catalogHandler) GetProductById(ctx echo.Context, id generated.ProductId) error {
	product, err := h.store.GetByID(ctx.Request().Context(), id)
	if err != nil {
		if errors.Is(err, errProductNotFound) {
			return newProductNotFoundError(id.String())
		}
		return err
	}

	return ctx.JSON(http.StatusOK, product)
}

func (h *catalogHandler) UpdateProduct(ctx echo.Context, id generated.ProductId) error {
	var req generated.UpdateProductJSONRequestBody
	if err := ctx.Bind(&req); err != nil {
		return newInvalidBodyError()
	}

	if err := validateUpdateProduct(req); err != nil {
		return err
	}

	product, err := h.store.Update(ctx.Request().Context(), id, req)
	if err != nil {
		if errors.Is(err, errProductNotFound) {
			return newProductNotFoundError(id.String())
		}
		return err
	}

	return ctx.JSON(http.StatusOK, product)
}

func getenv(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}
