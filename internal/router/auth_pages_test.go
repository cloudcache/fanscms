package router

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServeAccountSubscriptionsPageUsesTenantRuntimeAPI(t *testing.T) {
	t.Parallel()

	r := &Router{cfg: Config{PlatformDomain: "example.com"}}
	req := httptest.NewRequest("GET", "https://alice.example.com/_cms/account/subscriptions", nil)
	rec := httptest.NewRecorder()

	r.serveAccountSubscriptionsPage(rec, req, &TenantInfo{Slug: "alice"})

	body := rec.Body.String()
	if !strings.Contains(body, `/api/v1/my-subscriptions`) {
		t.Fatalf("subscriptions page should fetch /api/v1/my-subscriptions, got:\n%s", body)
	}
	if !strings.Contains(body, `/_cms/subscribe?order_no=`) {
		t.Fatalf("subscriptions page should link pending subscriptions to order status page, got:\n%s", body)
	}
	if !strings.Contains(body, `/_cms/login?return_to=/_cms/account/subscriptions`) {
		t.Fatalf("subscriptions page should redirect to tenant runtime login, got:\n%s", body)
	}
	if !strings.Contains(body, `/_cms/subscribe`) {
		t.Fatalf("subscriptions page should link to /_cms/subscribe, got:\n%s", body)
	}
}

func TestServeSubscribePageSupportsOrderStatusFlow(t *testing.T) {
	t.Parallel()

	r := &Router{cfg: Config{PlatformDomain: "example.com"}}
	req := httptest.NewRequest("GET", "https://alice.example.com/_cms/subscribe", nil)
	rec := httptest.NewRecorder()

	r.serveSubscribePage(rec, req, &TenantInfo{Slug: "alice"})

	body := rec.Body.String()
	if !strings.Contains(body, `/api/v1/orders/' + encodeURIComponent(ORDER_NO)`) {
		t.Fatalf("subscribe page should support order status polling, got:\n%s", body)
	}
	if !strings.Contains(body, `return_to: RETURN_TO`) {
		t.Fatalf("subscribe page should pass return_to when creating subscription order, got:\n%s", body)
	}
	if !strings.Contains(body, `statusOrderNo`) || !strings.Contains(body, `statusOrderState`) || !strings.Contains(body, `statusCreatedAt`) {
		t.Fatalf("subscribe page should render receipt-style order fields, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/my-subscriptions`) || !strings.Contains(body, `confirmSubscriptionReady()`) {
		t.Fatalf("subscribe page should confirm subscription activation after paid order, got:\n%s", body)
	}
	if !strings.Contains(body, `支付已完成，正在确认订阅权限`) {
		t.Fatalf("subscribe page should show paid-but-confirming hint, got:\n%s", body)
	}
	if !strings.Contains(body, `statusPrimaryLink`) || !strings.Contains(body, `重新选择套餐`) {
		t.Fatalf("subscribe page should expose terminal receipt actions, got:\n%s", body)
	}
	if !strings.Contains(body, `setTimeout(loadOrderStatus, 5000);`) {
		t.Fatalf("subscribe page should auto refresh pending orders, got:\n%s", body)
	}
}

func TestServeAccountPageUsesAccountAPIs(t *testing.T) {
	t.Parallel()

	r := &Router{cfg: Config{PlatformDomain: "example.com"}}
	req := httptest.NewRequest("GET", "https://alice.example.com/_cms/account", nil)
	rec := httptest.NewRecorder()

	r.serveAccountPage(rec, req, &TenantInfo{Slug: "alice"})

	body := rec.Body.String()
	if !strings.Contains(body, `/api/v1/my-subscriptions`) {
		t.Fatalf("account page should fetch subscription API, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/users/me`) {
		t.Fatalf("account page should fetch current user API, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/subscriptions/me/access`) {
		t.Fatalf("account page should fetch subscription access summary API, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/purchases`) {
		t.Fatalf("account page should fetch purchase API, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/wallet/me`) {
		t.Fatalf("account page should fetch wallet API, got:\n%s", body)
	}
	if !strings.Contains(body, `/_cms/recharge`) {
		t.Fatalf("account page should expose recharge entry, got:\n%s", body)
	}
	if !strings.Contains(body, `/_cms/subscribe?order_no=`) {
		t.Fatalf("account page should expose pending subscription status links, got:\n%s", body)
	}
	if !strings.Contains(body, `/_cms/purchase?purchase_id=`) {
		t.Fatalf("account page should expose pending purchase status links, got:\n%s", body)
	}
	if !strings.Contains(body, `id="refreshAccountBtn"`) {
		t.Fatalf("account page should expose refresh action, got:\n%s", body)
	}
	if !strings.Contains(body, `/_cms/login?return_to=/_cms/account`) {
		t.Fatalf("account page should redirect unauthenticated users to tenant login, got:\n%s", body)
	}
}

func TestServeAccountPurchasesPageUsesTenantPurchaseAPI(t *testing.T) {
	t.Parallel()

	r := &Router{cfg: Config{PlatformDomain: "example.com"}}
	req := httptest.NewRequest("GET", "https://alice.example.com/_cms/account/purchases", nil)
	rec := httptest.NewRecorder()

	r.serveAccountPurchasesPage(rec, req, &TenantInfo{Slug: "alice"})

	body := rec.Body.String()
	if !strings.Contains(body, `/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/purchases`) {
		t.Fatalf("purchases page should fetch tenant purchase API, got:\n%s", body)
	}
	if !strings.Contains(body, `/_cms/purchase?purchase_id=`) {
		t.Fatalf("purchases page should link to purchase detail status page, got:\n%s", body)
	}
	if !strings.Contains(body, `/_cms/login?return_to=/_cms/account/purchases`) {
		t.Fatalf("purchases page should redirect to tenant runtime login, got:\n%s", body)
	}
}

func TestServePurchasePageUsesContentContext(t *testing.T) {
	t.Parallel()

	r := &Router{cfg: Config{PlatformDomain: "example.com"}}
	req := httptest.NewRequest("GET", "https://alice.example.com/_cms/purchase?content_id=42&return_to=%2Fposts%2Fhello%2F", nil)
	rec := httptest.NewRecorder()

	r.servePurchasePage(rec, req, &TenantInfo{Slug: "alice"})

	body := rec.Body.String()
	if !strings.Contains(body, `var CONTENT_ID = "42";`) {
		t.Fatalf("purchase page should preserve content_id, got:\n%s", body)
	}
	if !strings.Contains(body, `var PURCHASE_ID = "";`) {
		t.Fatalf("purchase page should expose purchase_id variable, got:\n%s", body)
	}
	if !strings.Contains(body, `var RETURN_TO = "/posts/hello/";`) {
		t.Fatalf("purchase page should preserve return_to, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/content/"+encodeURIComponent(CONTENT_ID)+"/price`) {
		t.Fatalf("purchase page should fetch content price API, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/content/"+encodeURIComponent(CONTENT_ID)+"/purchased`) {
		t.Fatalf("purchase page should check purchased status API, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/content/"+encodeURIComponent(CONTENT_ID)+"/purchase`) {
		t.Fatalf("purchase page should call content purchase API, got:\n%s", body)
	}
	if !strings.Contains(body, `if(data.checkout_url)`) || !strings.Contains(body, `data.status==="pending_payment"`) {
		t.Fatalf("purchase page should handle checkout_url and pending_payment states, got:\n%s", body)
	}
	if !strings.Contains(body, `d.code===40200`) || !strings.Contains(body, `/_cms/recharge?return_to=`) {
		t.Fatalf("purchase page should redirect insufficient wallet balance to recharge, got:\n%s", body)
	}
}

func TestServePurchasePageUsesPurchaseDetailContext(t *testing.T) {
	t.Parallel()

	r := &Router{cfg: Config{PlatformDomain: "example.com"}}
	req := httptest.NewRequest("GET", "https://alice.example.com/_cms/purchase?purchase_id=99&content_id=42&return_to=%2Fposts%2Fhello%2F", nil)
	rec := httptest.NewRecorder()

	r.servePurchasePage(rec, req, &TenantInfo{Slug: "alice"})

	body := rec.Body.String()
	if !strings.Contains(body, `var PURCHASE_ID = "99";`) {
		t.Fatalf("purchase page should preserve purchase_id, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/purchases/"+encodeURIComponent(PURCHASE_ID)`) {
		t.Fatalf("purchase page should fetch purchase detail API, got:\n%s", body)
	}
	if !strings.Contains(body, `if(!loadPurchaseDetail()){`) {
		t.Fatalf("purchase page should prefer purchase detail path when purchase_id exists, got:\n%s", body)
	}
	if !strings.Contains(body, `item.order_status==="paid"`) || !strings.Contains(body, `item.order_status==="failed" || item.order_status==="cancelled"`) {
		t.Fatalf("purchase detail page should handle order-status confirmation branches, got:\n%s", body)
	}
	if !strings.Contains(body, `setTimeout(function(){ loadPurchaseDetail(); }, 5000);`) {
		t.Fatalf("purchase detail page should auto refresh pending purchases, got:\n%s", body)
	}
	if !strings.Contains(body, `订单 ID：`) || !strings.Contains(body, `订单号：`) || !strings.Contains(body, `订单状态：`) || !strings.Contains(body, `创建时间：`) {
		t.Fatalf("purchase detail page should render receipt-style fields, got:\n%s", body)
	}
}

func TestServeRechargePageUsesWalletAPIs(t *testing.T) {
	t.Parallel()

	r := &Router{cfg: Config{PlatformDomain: "example.com"}}
	req := httptest.NewRequest("GET", "https://alice.example.com/_cms/recharge?order_no=RCH-1&return_to=%2F_cms%2Faccount", nil)
	rec := httptest.NewRecorder()

	r.serveRechargePage(rec, req, &TenantInfo{Slug: "alice"})

	body := rec.Body.String()
	if !strings.Contains(body, `var ORDER_NO = "RCH-1";`) {
		t.Fatalf("recharge page should preserve order_no, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/wallet/me`) || !strings.Contains(body, `/api/v1/wallet/config`) {
		t.Fatalf("recharge page should fetch wallet APIs, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/wallet/recharge/"+encodeURIComponent(ORDER_NO)`) {
		t.Fatalf("recharge page should poll recharge order status, got:\n%s", body)
	}
	if !strings.Contains(body, `/api/v1/wallet/recharge`) || !strings.Contains(body, `payment_channel`) {
		t.Fatalf("recharge page should create recharge order, got:\n%s", body)
	}
	if !strings.Contains(body, `/_cms/login?return_to=`) {
		t.Fatalf("recharge page should redirect unauthenticated users to tenant login, got:\n%s", body)
	}
}
