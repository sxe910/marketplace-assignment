// Package httpapi wires the HTTP router: middleware, routes and handlers.
package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/httprate"

	"eneba-marketplace/backend/internal/auth"
	"eneba-marketplace/backend/internal/catalog"
	"eneba-marketplace/backend/internal/checkout"
	"eneba-marketplace/backend/internal/homepage"
	"eneba-marketplace/backend/internal/httpx"
)

type Deps struct {
	Logger      *slog.Logger
	CORSOrigins []string
	Tokens      *auth.Tokens
	Auth        *auth.Handler
	Catalog     *catalog.Handler
	Checkout    *checkout.Handler
	Homepage    *homepage.Handler
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(requestLogger(d.Logger))
	r.Use(recoverer(d.Logger))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: d.CORSOrigins,
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Authorization", "Content-Type", "Idempotency-Key"},
		ExposedHeaders: []string{"X-Request-Id"},
		MaxAge:         600,
	}))
	r.Use(middleware.Timeout(15 * time.Second))

	// Render's health check. Deliberately does NOT touch the database, so it
	// never wakes the Neon compute.
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/api", func(r chi.Router) {
		// Catalog and search (public)
		r.Get("/lookups", d.Catalog.Lookups)
		r.Get("/products", d.Catalog.ListProducts)
		r.Get("/products/{slug}", d.Catalog.GetProduct)
		r.Get("/search/suggest", d.Catalog.Suggest)
		r.Post("/cart/quote", d.Catalog.Quote)

		// Homepage (public)
		r.Get("/homepage", d.Homepage.Layout)
		r.Get("/blocks/{id}", d.Homepage.Block)

		// Auth: rate limited per IP against password guessing. Each attempt
		// also costs 32 MiB of argon2id work, which the hasher caps separately.
		r.Group(func(r chi.Router) {
			r.Use(httprate.LimitByIP(10, time.Minute))
			r.Post("/auth/register", d.Auth.Register)
			r.Post("/auth/login", d.Auth.Login)
		})

		// Payment provider callback: authenticated by its HMAC signature.
		r.Post("/payments/webhook", d.Checkout.Webhook)

		// Signed-in users
		r.Group(func(r chi.Router) {
			r.Use(auth.Require(d.Tokens))
			r.Get("/me", d.Auth.Me)
			r.Post("/orders", d.Checkout.CreateOrder)
			r.Get("/orders", d.Checkout.ListOrders)
			r.Get("/orders/{id}", d.Checkout.GetOrder)
			r.Post("/orders/{id}/pay", d.Checkout.Pay)
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NotFound("route not found"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed"))
	})
	return r
}
