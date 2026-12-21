module github.com/go-openapi/core/json/lexers/yaml-lexer

go 1.26.0

require (
	github.com/go-openapi/core/json v0.0.5
	github.com/go-openapi/go-yaml v0.0.7
	github.com/go-openapi/swag/pools v0.30.1
	github.com/go-openapi/testify/v2 v2.9.0
)

require github.com/go-openapi/swag/conv v0.30.1 // indirect

replace github.com/go-openapi/core/json => ../..
