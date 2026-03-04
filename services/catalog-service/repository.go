package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	generated "github.com/example/marketplace/catalog-service/internal/api/generated"
)

var errProductNotFound = errors.New("product not found")

type productStore struct {
	db *sql.DB
}

type rowScanner interface {
	Scan(dest ...any) error
}

func openDB(databaseURL string) (*sql.DB, error) {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return db, nil
}

func newProductStore(db *sql.DB) *productStore {
	return &productStore{db: db}
}

func (s *productStore) Create(ctx context.Context, req generated.ProductCreate) (generated.ProductResponse, error) {
	row := s.db.QueryRowContext(
		ctx,
		`INSERT INTO products (id, name, description, price, stock, category, status)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id, name, description, price, stock, category, status, created_at, updated_at`,
		uuid.New(),
		req.Name,
		nullableStringValue(req.Description),
		req.Price,
		req.Stock,
		req.Category,
		string(req.Status),
	)

	product, err := scanProduct(row)
	if err != nil {
		return generated.ProductResponse{}, fmt.Errorf("create product: %w", err)
	}

	return product, nil
}

func (s *productStore) GetByID(ctx context.Context, id generated.ProductId) (generated.ProductResponse, error) {
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, name, description, price, stock, category, status, created_at, updated_at
		 FROM products
		 WHERE id = $1`,
		id,
	)

	product, err := scanProduct(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return generated.ProductResponse{}, errProductNotFound
		}
		return generated.ProductResponse{}, fmt.Errorf("get product by id: %w", err)
	}

	return product, nil
}

func (s *productStore) List(ctx context.Context, page, size int32, status *generated.ProductStatus, category *string) (generated.ProductPageResponse, error) {
	filters, args := buildFilters(status, category)
	whereSQL := strings.Join(filters, " AND ")

	var total int64
	countQuery := `SELECT COUNT(*) FROM products WHERE ` + whereSQL
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return generated.ProductPageResponse{}, fmt.Errorf("count products: %w", err)
	}

	offset := int64(page) * int64(size)
	listArgs := append(append([]any{}, args...), size, offset)
	limitPlaceholder := len(listArgs) - 1
	offsetPlaceholder := len(listArgs)
	listQuery := fmt.Sprintf(
		`SELECT id, name, description, price, stock, category, status, created_at, updated_at
		 FROM products
		 WHERE %s
		 ORDER BY created_at ASC, id ASC
		 LIMIT $%d OFFSET $%d`,
		whereSQL,
		limitPlaceholder,
		offsetPlaceholder,
	)

	rows, err := s.db.QueryContext(ctx, listQuery, listArgs...)
	if err != nil {
		return generated.ProductPageResponse{}, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	items := make([]generated.ProductResponse, 0)
	for rows.Next() {
		product, err := scanProduct(rows)
		if err != nil {
			return generated.ProductPageResponse{}, fmt.Errorf("scan product list item: %w", err)
		}
		items = append(items, product)
	}

	if err := rows.Err(); err != nil {
		return generated.ProductPageResponse{}, fmt.Errorf("iterate product rows: %w", err)
	}

	return generated.ProductPageResponse{
		Items:         items,
		TotalElements: total,
		Page:          page,
		Size:          size,
	}, nil
}

func (s *productStore) Update(ctx context.Context, id generated.ProductId, req generated.ProductUpdate) (generated.ProductResponse, error) {
	row := s.db.QueryRowContext(
		ctx,
		`UPDATE products
		 SET name = $2,
		     description = $3,
		     price = $4,
		     stock = $5,
		     category = $6,
		     status = $7
		 WHERE id = $1
		 RETURNING id, name, description, price, stock, category, status, created_at, updated_at`,
		id,
		req.Name,
		nullableStringValue(req.Description),
		req.Price,
		req.Stock,
		req.Category,
		string(req.Status),
	)

	product, err := scanProduct(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return generated.ProductResponse{}, errProductNotFound
		}
		return generated.ProductResponse{}, fmt.Errorf("update product: %w", err)
	}

	return product, nil
}

func (s *productStore) Archive(ctx context.Context, id generated.ProductId) (generated.ProductResponse, error) {
	row := s.db.QueryRowContext(
		ctx,
		`UPDATE products
		 SET status = $2
		 WHERE id = $1
		 RETURNING id, name, description, price, stock, category, status, created_at, updated_at`,
		id,
		string(generated.ARCHIVED),
	)

	product, err := scanProduct(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return generated.ProductResponse{}, errProductNotFound
		}
		return generated.ProductResponse{}, fmt.Errorf("archive product: %w", err)
	}

	return product, nil
}

func buildFilters(status *generated.ProductStatus, category *string) ([]string, []any) {
	filters := []string{"1 = 1"}
	args := make([]any, 0, 2)

	if status != nil {
		args = append(args, string(*status))
		filters = append(filters, fmt.Sprintf("status = $%d", len(args)))
	}

	if category != nil {
		args = append(args, *category)
		filters = append(filters, fmt.Sprintf("category = $%d", len(args)))
	}

	return filters, args
}

func scanProduct(scanner rowScanner) (generated.ProductResponse, error) {
	var (
		id          uuid.UUID
		description sql.NullString
		status      string
		product     generated.ProductResponse
	)

	if err := scanner.Scan(
		&id,
		&product.Name,
		&description,
		&product.Price,
		&product.Stock,
		&product.Category,
		&status,
		&product.CreatedAt,
		&product.UpdatedAt,
	); err != nil {
		return generated.ProductResponse{}, err
	}

	product.Id = generated.ProductId(id)
	product.Status = generated.ProductStatus(status)
	if description.Valid {
		descriptionValue := description.String
		product.Description = &descriptionValue
	}

	return product, nil
}

func nullableStringValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}
