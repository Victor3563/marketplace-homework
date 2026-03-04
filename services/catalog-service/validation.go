package main

import (
	"math"
	"strconv"

	generated "github.com/example/marketplace/catalog-service/internal/api/generated"
)

func validateListProducts(params generated.ListProductsParams) error {
	violations := make([]validationViolation, 0, 3)

	if params.Page != nil && *params.Page < 0 {
		violations = append(violations, validationViolation{
			Field:   "page",
			Message: "must be greater than or equal to 0",
		})
	}

	if params.Size != nil && *params.Size < 1 {
		violations = append(violations, validationViolation{
			Field:   "size",
			Message: "must be greater than or equal to 1",
		})
	}

	if params.Category != nil {
		violations = append(violations, validateStringBounds("category", *params.Category, 1, 100)...)
	}

	if params.Status != nil && !isValidProductStatus(*params.Status) {
		violations = append(violations, validationViolation{
			Field:   "status",
			Message: "must be one of ACTIVE, INACTIVE, ARCHIVED",
		})
	}

	if len(violations) == 0 {
		return nil
	}
	return newValidationError(violations...)
}

func validateCreateProduct(req generated.ProductCreate) error {
	return validateProductPayload(req.Name, req.Description, req.Price, req.Stock, req.Category, req.Status)
}

func validateUpdateProduct(req generated.ProductUpdate) error {
	return validateProductPayload(req.Name, req.Description, req.Price, req.Stock, req.Category, req.Status)
}

func validateProductPayload(
	name string,
	description *string,
	price float64,
	stock int32,
	category string,
	status generated.ProductStatus,
) error {
	violations := make([]validationViolation, 0, 8)

	violations = append(violations, validateStringBounds("name", name, 1, 255)...)

	if description != nil && len(*description) > 4000 {
		violations = append(violations, validationViolation{
			Field:   "description",
			Message: "must have length less than or equal to 4000",
		})
	}

	if math.IsNaN(price) || math.IsInf(price, 0) || price < 0.01 {
		violations = append(violations, validationViolation{
			Field:   "price",
			Message: "must be greater than or equal to 0.01",
		})
	}

	if stock < 0 {
		violations = append(violations, validationViolation{
			Field:   "stock",
			Message: "must be greater than or equal to 0",
		})
	}

	violations = append(violations, validateStringBounds("category", category, 1, 100)...)

	if !isValidProductStatus(status) {
		violations = append(violations, validationViolation{
			Field:   "status",
			Message: "must be one of ACTIVE, INACTIVE, ARCHIVED",
		})
	}

	if len(violations) == 0 {
		return nil
	}
	return newValidationError(violations...)
}

func validateStringBounds(field, value string, min, max int) []validationViolation {
	violations := make([]validationViolation, 0, 2)

	if len(value) < min {
		violations = append(violations, validationViolation{
			Field:   field,
			Message: "must have length greater than or equal to " + strconv.Itoa(min),
		})
	}

	if len(value) > max {
		violations = append(violations, validationViolation{
			Field:   field,
			Message: "must have length less than or equal to " + strconv.Itoa(max),
		})
	}

	return violations
}

func isValidProductStatus(status generated.ProductStatus) bool {
	switch status {
	case generated.ACTIVE, generated.INACTIVE, generated.ARCHIVED:
		return true
	default:
		return false
	}
}
