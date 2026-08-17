// Package docs serves the OpenAPI specification and a Swagger UI page.
//
// The spec is embedded in the binary rather than generated at build time, so
// `docker compose up` always serves docs that ship with the image and the
// image needs no code-generation toolchain. The annotations on the handlers
// follow swaggo conventions, so `swag init` can regenerate this file's
// openapi.yaml if the project later adopts that pipeline.
package docs

import (
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"
)

//go:embed openapi.yaml
var openAPISpec []byte

// swaggerUI is a standalone Swagger UI page pointed at our embedded spec.
const swaggerUI = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Hospital Middleware API</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5.17.14/swagger-ui.css">
  <style>body { margin: 0; background: #fafafa; }</style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5.17.14/swagger-ui-bundle.js" crossorigin></script>
  <script>
    window.onload = function () {
      window.ui = SwaggerUIBundle({
        url: "./openapi.yaml",
        dom_id: "#swagger-ui",
        deepLinking: true,
        persistAuthorization: true,
        presets: [SwaggerUIBundle.presets.apis],
        layout: "BaseLayout"
      });
    };
  </script>
</body>
</html>`

// Register mounts the documentation routes:
//
//	GET /docs              Swagger UI
//	GET /docs/openapi.yaml the raw OpenAPI 3.0 document
func Register(router gin.IRouter) {
	router.GET("/docs", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/docs/")
	})
	router.GET("/docs/", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(swaggerUI))
	})
	router.GET("/docs/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml; charset=utf-8", openAPISpec)
	})
}

// Spec exposes the embedded document, which the tests assert stays parseable.
func Spec() []byte { return openAPISpec }
