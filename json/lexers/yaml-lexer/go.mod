module github.com/go-openapi/core/json/lexers/yaml-lexer

go 1.26.0

require (
	github.com/go-openapi/core/json v0.0.3
	github.com/go-openapi/go-yaml v0.0.0-00010101000000-000000000000
	github.com/go-openapi/swag/pools v0.29.2
	github.com/go-openapi/testify/v2 v2.8.1
)

require github.com/go-openapi/swag/conv v0.29.2 // indirect

replace github.com/go-openapi/core/json => ../..

replace github.com/go-openapi/go-yaml => /home/fred/src/github.com/go-openapi/go-yaml
