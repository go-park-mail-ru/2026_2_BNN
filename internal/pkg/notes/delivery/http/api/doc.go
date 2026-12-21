package api

//go:generate go tool oapi-codegen -config oapi_models.yaml ../../../../../../docs/openapi.yaml
//go:generate go tool oapi-codegen -config oapi_gen.yaml ../../../../../../docs/openapi.yaml
//go:generate go tool easyjson -all models.gen.go
