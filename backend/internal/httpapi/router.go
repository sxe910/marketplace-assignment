// Package httpapi wires the HTTP router: middleware, routes and handlers.
package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"eneba-marketplace/backend/internal/auth"
	"eneba-marketplace/backend/internal/catalog"
	"eneba-marketplace/backend/internal/checkout"
	"eneba-marketplace/backend/internal/homepage"
	"eneba-marketplace/backend/internal/httpx"
)

type Deps struct {
	Logger      *slog.Logger
	CORSOrigins []string
	// Reverse proxies in front of the API (see config.TrustedProxyHops).
	TrustedProxyHops int
	Tokens           *auth.Tokens
	Auth             *auth.Handler
	Catalog          *catalog.Handler
	Checkout         *checkout.Handler
	Homepage         *homepage.Handler
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(clientIP(d.TrustedProxyHops))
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
		// Payment provider callback: authenticated by its HMAC signature, and
		// outside the per-IP limits (every event comes from the provider's IPs).
		r.Post("/payments/webhook", d.Checkout.Webhook)

		r.Group(func(r chi.Router) {
			// A ceiling for everything a browser calls, so one client can't
			// flood the API (and wake Neon) however it spreads its requests.
			r.Use(limitByIP(300, time.Minute))

			// Catalog and search (public)
			r.Get("/lookups", d.Catalog.Lookups)
			r.Get("/products", d.Catalog.ListProducts)
			r.Get("/products/{slug}", d.Catalog.GetProduct)
			r.Get("/search/suggest", d.Catalog.Suggest)
			r.Post("/cart/quote", d.Catalog.Quote)

			// Homepage (public)
			r.Get("/homepage", d.Homepage.Layout)
			r.Get("/blocks/{id}", d.Homepage.Block)

			// Auth. Each attempt costs 32 MiB of argon2id work (capped by the
			// hasher's semaphore). Login: 10/min per IP here, plus a per-email
			// limit in the handler against guesses spread over many IPs.
			// Register: a tight per-IP limit, since every account can hold key
			// reservations and the endpoint tells whether an email is taken.
			r.With(limitByIP(10, time.Minute)).Post("/auth/login", d.Auth.Login)
			r.With(limitByIP(5, time.Hour)).Post("/auth/register", d.Auth.Register)

			// Signed-in users
			r.Group(func(r chi.Router) {
				r.Use(auth.Require(d.Tokens))
				r.Get("/me", d.Auth.Me)
				r.Get("/orders", d.Checkout.ListOrders)
				r.Get("/orders/{id}", d.Checkout.GetOrder)
				// Per account: placing orders reserves stock for everyone
				// else, and each payment attempt hits the card provider (card
				// testing).
				r.With(limitByUser(10, time.Minute)).Post("/orders", d.Checkout.CreateOrder)
				r.With(limitByUser(10, 10*time.Minute)).Post("/orders/{id}/pay", d.Checkout.Pay)
			})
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
