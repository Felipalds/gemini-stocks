package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/joho/godotenv"
	"go.uber.org/zap"

	"github.com/Felipalds/gemini-stocks/internal/database" // Update with your actual module path
	"github.com/Felipalds/gemini-stocks/internal/handlers" // Update with your actual module path
	"github.com/Felipalds/gemini-stocks/internal/models"   // Update with your actual module path
	"github.com/Felipalds/gemini-stocks/internal/services" // Update with your actual module path
)

func main() {
	// 1. Initialize Logger (Zap)
	// In production, use zap.NewProduction()
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()
	sugar := logger.Sugar()

	// 2. Load environment variables
	if err := godotenv.Load(); err != nil {
		sugar.Warn(".env file not found, using system environment variables")
	}

	// 3. Connect to Database
	db, err := database.NewConnection()
	if err != nil {
		sugar.Fatalf("Failed to connect to database: %v", err)
	}

	// Auto-Migrate Models
	// This will create the "transactions" table in SQLite automatically
	if err := db.AutoMigrate(&models.Transaction{}, &models.Ticker{}, &models.TickerHistory{}, &models.PortfolioGoal{}, &models.GoalAllocation{}, &models.Currency{}, &models.Expense{}, &models.Budget{}, &models.ExpenseCategory{}, &models.MerchantAlias{}, &models.FixedBalance{}, &models.PortfolioSnapshot{}, &models.Dividend{}, &models.Setting{}); err != nil {
		sugar.Fatalf("Database migration failed: %v", err)
	}

	sugar.Info("Database migrations completed successfully")
	handlers.MigrateLegacyFixedBalances(db, sugar)
	handlers.DeduplicateSnapshotsPerDay(db, sugar)

	sugar.Info("SQLite connection established successfully!")

	// 4. Configure Router (Chi)
	r := chi.NewRouter()
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"https://*", "http://*"}, // Allow localhost
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	//services
	financeService := services.NewFinanceService(sugar)
	backupService := services.NewBackupService(db, sugar)
	newsService := services.NewNewsService(sugar)

	//handlers

	dataHandler := handlers.NewDataHandler(db, sugar)
	transactionHandler := handlers.NewTransactionHandler(db, sugar, financeService)
	priceHandler := handlers.NewPriceHandler(db, sugar, financeService)
	tickerHistoryHandler := handlers.NewTickerHistoryHandler(db, sugar, financeService)
	variationHandler := handlers.NewVariationHandler(db, sugar, financeService)
	goalHandler := handlers.NewGoalHandler(db, sugar)
	currencyHandler := handlers.NewCurrencyHandler(db, sugar, financeService)
	expenseHandler := handlers.NewExpenseHandler(db, sugar)
	budgetHandler := handlers.NewBudgetHandler(db, sugar)
	expenseCategoryHandler := handlers.NewExpenseCategoryHandler(db, sugar)
	fixedBalanceHandler := handlers.NewFixedBalanceHandler(db, sugar)
	snapshotHandler := handlers.NewPortfolioSnapshotHandler(db, sugar)
	portfolioHistoryHandler := handlers.NewPortfolioHistoryHandler(db, sugar, financeService)
	dividendHandler := handlers.NewDividendHandler(db, sugar, financeService)
	settingHandler := handlers.NewSettingHandler(db, sugar)
	backupHandler := handlers.NewBackupHandler(sugar, backupService)
	newsHandler := handlers.NewNewsHandler(db, sugar, newsService)

	// Basic Middleware
	r.Use(middleware.RequestID) // Unique ID for each request
	r.Use(middleware.RealIP)    // Get real client IP
	r.Use(middleware.Logger)    // Log API requests
	r.Use(middleware.Recoverer) // Recover from panics without crashing

	// 5. Routes (Health Check)
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("API is running 🚀"))
	})

	r.Route("/transactions", func(r chi.Router) {
		r.Post("/", transactionHandler.Create)
		r.Get("/", transactionHandler.GetAll)
		r.Post("/import", transactionHandler.ImportExcel)
		r.Post("/backfill-rates", transactionHandler.BackfillRates)
		r.Put("/{id}", transactionHandler.Update)
		r.Delete("/{id}", transactionHandler.Delete)
	})

	r.Route("/data", func(r chi.Router) {
		r.Get("/summary", dataHandler.GetSummary)
	})

	r.Route("/news", func(r chi.Router) {
		r.Get("/", newsHandler.GetNews)
		r.Post("/refresh", newsHandler.RefreshNews)
	})

	r.Route("/prices", func(r chi.Router) {
		r.Get("/", priceHandler.GetAll)
		r.Post("/refresh", priceHandler.RefreshPrices)
		r.Post("/refresh-one", priceHandler.RefreshOne)
		r.Put("/", priceHandler.UpdatePrice)
	})

	r.Route("/tickers", func(r chi.Router) {
		// Symbol is a query param (?symbol=BTC/USD), not a path segment, so pairs
		// with a slash survive Chi's %2F handling — same pattern as /prices/refresh-one.
		r.Get("/history", tickerHistoryHandler.GetHistory)
		r.Post("/history/sync", tickerHistoryHandler.SyncHistory)
		r.Get("/variations", variationHandler.GetVariations)
		r.Get("/intraday", variationHandler.GetIntraday)
	})

	r.Route("/goal", func(r chi.Router) {
		r.Get("/", goalHandler.GetGoal)
		r.Post("/", goalHandler.SaveGoal)
	})

	r.Route("/currencies", func(r chi.Router) {
		r.Get("/", currencyHandler.GetCurrencies)
		r.Get("/usd", currencyHandler.GetUSDRate)
		r.Put("/usd", currencyHandler.SetUSDRate)
		r.Get("/btc", currencyHandler.GetBTCRate)
		r.Get("/rate", currencyHandler.GetEffectiveRate)
		r.Post("/refresh", currencyHandler.RefreshUSDRate)
		r.Post("/btc/refresh", currencyHandler.RefreshBTCRate)
	})

	r.Route("/settings", func(r chi.Router) {
		r.Get("/", settingHandler.Get)
		r.Put("/", settingHandler.Update)
	})

	r.Route("/backups", func(r chi.Router) {
		r.Get("/", backupHandler.List)
		r.Post("/", backupHandler.Create)
		r.Get("/download/{name}", backupHandler.Download)
	})

	r.Route("/expenses", func(r chi.Router) {
		r.Post("/", expenseHandler.Create)
		r.Get("/", expenseHandler.List)
		r.Post("/import", expenseHandler.ImportPreview)
		r.Post("/import/confirm", expenseHandler.ImportConfirm)
		r.Put("/{id}", expenseHandler.Update)
		r.Delete("/{id}", expenseHandler.Delete)
		r.Get("/totals", expenseHandler.Totals)
		r.Get("/categories", expenseHandler.Categories)
		r.Get("/analytics", expenseHandler.Analytics)
	})

	r.Route("/budgets", func(r chi.Router) {
		r.Get("/", budgetHandler.List)
		r.Post("/", budgetHandler.Create)
		r.Put("/{id}", budgetHandler.Update)
		r.Delete("/{id}", budgetHandler.Delete)
	})

	r.Route("/expense-categories", func(r chi.Router) {
		r.Get("/", expenseCategoryHandler.List)
		r.Post("/", expenseCategoryHandler.Create)
		r.Put("/{id}", expenseCategoryHandler.Update)
		r.Delete("/{id}", expenseCategoryHandler.Delete)
	})

	r.Route("/fixed-balances", func(r chi.Router) {
		r.Get("/", fixedBalanceHandler.List)
		r.Post("/", fixedBalanceHandler.Create)
		r.Put("/{id}", fixedBalanceHandler.Update)
		r.Delete("/{id}", fixedBalanceHandler.Delete)
	})

	r.Route("/snapshots", func(r chi.Router) {
		r.Get("/", snapshotHandler.List)
		r.Post("/", snapshotHandler.Create)
		r.Delete("/{id}", snapshotHandler.Delete)
	})

	r.Route("/dividends", func(r chi.Router) {
		r.Get("/", dividendHandler.List)
		r.Post("/", dividendHandler.Create)
		r.Get("/summary", dividendHandler.Summary)
		r.Get("/sync/preview", dividendHandler.SyncPreview)
		r.Post("/sync", dividendHandler.SyncConfirm)
		r.Put("/{id}", dividendHandler.Update)
		r.Delete("/{id}", dividendHandler.Delete)
	})

	r.Route("/portfolio", func(r chi.Router) {
		r.Get("/history", portfolioHistoryHandler.GetHistory)
		r.Post("/history/backfill", portfolioHistoryHandler.Backfill)
	})

	// Background job: scheduled SQLite backups (no-op until enabled in Settings).
	backupService.Start()

	// Background job: keep monthly history fresh for owned symbols so the News
	// page's monthly/yearly variations populate automatically (no manual sync).
	go func() {
		time.Sleep(10 * time.Second) // let the server finish booting
		handlers.SyncAllOwnedHistory(db, financeService, sugar)
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			handlers.SyncAllOwnedHistory(db, financeService, sugar)
		}
	}()

	// 6. Start Server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	sugar.Infof("Server running on port %s", port)
	if err := http.ListenAndServe(fmt.Sprintf(":%s", port), r); err != nil {
		sugar.Fatalf("Error starting server: %s", err)
	}
}
