package main

//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.4.1 -generate types,server,spec -package generated -o internal/api/generated/api.gen.go openapi/openapi.yaml
