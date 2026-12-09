package subscription

import (
	"gorm.io/gorm"
)

// Repository handles data access for subscription-related entities.
type Repository struct {
	db *gorm.DB
}

// NewRepository creates a new subscription Repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// ---- SubscriptionProduct ----

// ListActiveProducts returns all products with status "active".
func (r *Repository) ListActiveProducts() ([]SubscriptionProduct, error) {
	var products []SubscriptionProduct
	err := r.db.Where("status = ?", "active").Order("created_at DESC").Find(&products).Error
	return products, err
}

// ListAllProducts returns all products (for admin).
func (r *Repository) ListAllProducts() ([]SubscriptionProduct, error) {
	var products []SubscriptionProduct
	err := r.db.Order("created_at DESC").Find(&products).Error
	return products, err
}

// FindProductByID retrieves a product by its ID.
func (r *Repository) FindProductByID(id uint) (*SubscriptionProduct, error) {
	var product SubscriptionProduct
	if err := r.db.First(&product, id).Error; err != nil {
		return nil, err
	}
	return &product, nil
}

// CreateProduct persists a new subscription product.
func (r *Repository) CreateProduct(product *SubscriptionProduct) error {
	return r.db.Create(product).Error
}

// UpdateProduct saves changes to an existing product.
func (r *Repository) UpdateProduct(product *SubscriptionProduct) error {
	return r.db.Save(product).Error
}

// UpdateProductStatus updates only the status field of a product.
func (r *Repository) UpdateProductStatus(id uint, status string) error {
	return r.db.Model(&SubscriptionProduct{}).Where("id = ?", id).Update("status", status).Error
}

// ---- Order ----

// CreateOrder persists a new order.
func (r *Repository) CreateOrder(order *Order) error {
	return r.db.Create(order).Error
}

// FindOrderByOrderNo retrieves an order by its unique order number.
func (r *Repository) FindOrderByOrderNo(orderNo string) (*Order, error) {
	var order Order
	if err := r.db.Where("order_no = ?", orderNo).First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

// FindPendingOrderByUserAndProduct checks if a user already has a pending order for a product.
// FindOrderByTradeNo looks up an order by the provider transaction reference
// (Stripe PaymentIntent for new orders, Checkout Session for legacy ones).
func (r *Repository) FindOrderByTradeNo(tradeNo string) (*Order, error) {
	if tradeNo == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var order Order
	if err := r.db.Where("payment_trade_no = ?", tradeNo).Order("id DESC").First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

func (r *Repository) FindPendingOrderByUserAndProduct(userID uint64, productID uint) (*Order, error) {
	var order Order
	err := r.db.Where("user_id = ? AND product_id = ? AND status = ?", userID, productID, "pending").
		First(&order).Error
	if err != nil {
		return nil, err
	}
	return &order, nil
}

// FindOrderByIdempotencyKey retrieves an order by its idempotency key.
func (r *Repository) FindOrderByIdempotencyKey(key string) (*Order, error) {
	var order Order
	err := r.db.Where("idempotency_key = ?", key).First(&order).Error
	if err != nil {
		return nil, err
	}
	return &order, nil
}

// UpdateOrder saves changes to an existing order.
func (r *Repository) UpdateOrder(order *Order) error {
	return r.db.Save(order).Error
}

// ListOrders retrieves a paginated list of orders with optional filters.
func (r *Repository) ListOrders(params OrderListParams) ([]Order, int64, error) {
	query := r.db.Model(&Order{})

	if params.UserID > 0 {
		query = query.Where("user_id = ?", params.UserID)
	}
	if params.Status != "" {
		query = query.Where("status = ?", params.Status)
	}
	if params.ProductID > 0 {
		query = query.Where("product_id = ?", params.ProductID)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var orders []Order
	offset := (params.Page - 1) * params.PerPage
	if err := query.Offset(offset).Limit(params.PerPage).Order("created_at DESC").Find(&orders).Error; err != nil {
		return nil, 0, err
	}

	return orders, total, nil
}

// ---- Subscription ----

// CreateSubscription persists a new subscription record.
func (r *Repository) CreateSubscription(sub *Subscription) error {
	return r.db.Create(sub).Error
}

// FindSubscriptionsByUserID retrieves all subscriptions for a given user.
func (r *Repository) FindSubscriptionsByUserID(userID uint64) ([]Subscription, error) {
	var subs []Subscription
	err := r.db.Where("user_id = ?", userID).Order("created_at DESC").Find(&subs).Error
	return subs, err
}

// UpdateSubscription saves changes to an existing subscription.
func (r *Repository) UpdateSubscription(sub *Subscription) error {
	return r.db.Save(sub).Error
}

// FindActiveByUserID retrieves all active, trialing, grace_period, or past_due
// subscriptions for a given user, with the associated product preloaded.
func (r *Repository) FindActiveByUserID(userID uint64) ([]Subscription, error) {
	var subs []Subscription
	err := r.db.
		Preload("Product").
		Where("user_id = ? AND status IN ?", userID, []string{"active", "trialing", "grace_period", "past_due"}).
		Order("created_at DESC").
		Find(&subs).Error
	return subs, err
}
