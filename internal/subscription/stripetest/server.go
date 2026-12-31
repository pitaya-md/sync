package stripetest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	stripe "github.com/stripe/stripe-go/v86"
)

type object = map[string]any

type Server struct {
	mu       sync.Mutex
	address  string
	secret   string
	amount   int64
	currency string
	count    int
	objects  map[string]object
	calls    []string
	last     url.Values
	mux      *http.ServeMux
}

type Event struct {
	Body      []byte
	Signature string
}

func NewServer(address, webhookSecret string, amount int64, currency string) *Server {
	s := &Server{address: address, secret: webhookSecret, amount: amount, currency: currency, objects: make(map[string]object), mux: http.NewServeMux()}
	s.mux.HandleFunc("POST /v1/customers", s.createCustomer)
	s.mux.HandleFunc("GET /v1/customers/{id}", s.show)
	s.mux.HandleFunc("POST /v1/checkout/sessions", s.createCheckout)
	s.mux.HandleFunc("GET /v1/checkout/sessions/{id}", s.show)
	s.mux.HandleFunc("POST /v1/checkout/sessions/{id}/expire", s.expireCheckout)
	s.mux.HandleFunc("GET /v1/subscriptions/{id}", s.show)
	s.mux.HandleFunc("POST /v1/subscriptions/{id}", s.updateSubscription)
	s.mux.HandleFunc("DELETE /v1/subscriptions/{id}", s.cancelSubscription)
	s.mux.HandleFunc("GET /v1/invoice_payments", s.listInvoicePayments)
	s.mux.HandleFunc("POST /v1/billing_portal/sessions", s.createPortal)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = r.ParseForm()
	s.calls = append(s.calls, r.Method+" "+r.URL.Path)
	s.last = r.Form
	s.mux.ServeHTTP(w, r)
}

func (s *Server) Object(id string) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.objects[id])
}

func (s *Server) Change(id string, fields map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, value := range fields {
		s.objects[id][key] = value
	}
}

func (s *Server) LastRequest() (string, url.Values) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[len(s.calls)-1], s.last
}

func (s *Server) Pay(checkoutID string) (subscriptionID, intentID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	checkout := s.objects[checkoutID]
	customerID := checkout["customer"].(string)
	subscriptionID, cardID := s.id("sub"), s.id("pm")
	start := time.Now()
	s.objects[subscriptionID] = object{
		"id": subscriptionID, "object": "subscription", "customer": customerID, "status": "active", "currency": s.currency,
		"metadata": checkout["metadata"], "default_payment_method": cardID, "cancel_at_period_end": false,
		"items": object{"object": "list", "data": []any{object{
			"id": s.id("si"), "object": "subscription_item", "quantity": 1,
			"current_period_start": start.Unix(), "current_period_end": start.AddDate(0, 1, 0).Unix(),
			"price": object{
				"id": checkout["price"], "object": "price", "currency": s.currency, "unit_amount": s.amount,
				"recurring": object{"interval": "month", "interval_count": 1},
			},
		}}},
	}
	checkout["status"], checkout["subscription"], checkout["url"] = "complete", subscriptionID, nil
	s.objects[customerID]["invoice_settings"] = object{"default_payment_method": cardID}
	return subscriptionID, s.bill(subscriptionID)
}

func (s *Server) Renew(subscriptionID string) (intentID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bill(subscriptionID)
}

func (s *Server) ChangeCard(customerID string) (cardID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cardID = s.id("pm")
	s.objects[customerID]["invoice_settings"] = object{"default_payment_method": cardID}
	return cardID
}

func (s *Server) Event(kind, id string, previous map[string]any) Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sign(kind, clone(s.objects[id]), previous)
}

func (s *Server) PaidBackEvent(kind, intentID string, fields map[string]any) Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	described := object{"id": s.id("ch"), "payment_intent": intentID}
	for key, value := range fields {
		described[key] = value
	}
	return s.sign(kind, described, nil)
}

func (s *Server) sign(kind string, described object, previous map[string]any) Event {
	data := object{"object": described}
	if previous != nil {
		data["previous_attributes"] = previous
	}
	body, _ := json.Marshal(object{
		"id": s.id("evt"), "object": "event", "api_version": stripe.APIVersion, "created": time.Now().Unix(), "type": kind, "data": data,
	})
	signed := stripe.GenerateTestSignedPayload(&stripe.UnsignedPayload{Payload: body, Secret: s.secret})
	return Event{Body: body, Signature: signed.Header}
}

func (s *Server) bill(subscriptionID string) (intentID string) {
	invoiceID, paymentID := s.id("in"), s.id("inpay")
	intentID = s.id("pi")
	s.objects[paymentID] = object{
		"id": paymentID, "object": "invoice_payment", "status": "paid",
		"payment": object{"type": "payment_intent", "payment_intent": intentID},
		"invoice": object{
			"id": invoiceID, "object": "invoice",
			"parent": object{"type": "subscription_details", "subscription_details": object{"subscription": subscriptionID}},
		},
	}
	s.objects[subscriptionID]["latest_invoice"] = invoiceID
	return intentID
}

func (s *Server) createCustomer(w http.ResponseWriter, r *http.Request) {
	id := s.id("cus")
	s.objects[id] = object{"id": id, "object": "customer", "email": r.Form.Get("email")}
	answer(w, http.StatusOK, s.objects[id])
}

func (s *Server) createCheckout(w http.ResponseWriter, r *http.Request) {
	id := s.id("cs")
	s.objects[id] = object{
		"id": id, "object": "checkout.session", "status": "open", "customer": r.Form.Get("customer"), "mode": r.Form.Get("mode"),
		"url": s.address + "/pay/" + id, "client_reference_id": r.Form.Get("client_reference_id"),
		"success_url": r.Form.Get("success_url"), "cancel_url": r.Form.Get("cancel_url"),
		"metadata": object{"subscription_id": r.Form.Get("metadata[subscription_id]")}, "price": r.Form.Get("line_items[0][price]"),
	}
	answer(w, http.StatusOK, s.objects[id])
}

func (s *Server) createPortal(w http.ResponseWriter, r *http.Request) {
	if s.objects[r.Form.Get("customer")] == nil {
		missing(w)
		return
	}
	id := s.id("bps")
	s.objects[id] = object{
		"id": id, "object": "billing_portal.session", "customer": r.Form.Get("customer"), "return_url": r.Form.Get("return_url"),
		"flow": object{"type": r.Form.Get("flow_data[type]")}, "url": s.address + "/portal/" + id,
	}
	answer(w, http.StatusOK, s.objects[id])
}

func (s *Server) updateSubscription(w http.ResponseWriter, r *http.Request) {
	found := s.objects[r.PathValue("id")]
	if found == nil {
		missing(w)
		return
	}
	if card := r.Form.Get("default_payment_method"); card != "" {
		found["default_payment_method"] = card
	}
	answer(w, http.StatusOK, found)
}

func (s *Server) expireCheckout(w http.ResponseWriter, r *http.Request) {
	found := s.objects[r.PathValue("id")]
	if found == nil {
		missing(w)
		return
	}
	found["status"], found["url"] = "expired", nil
	answer(w, http.StatusOK, found)
}

func (s *Server) cancelSubscription(w http.ResponseWriter, r *http.Request) {
	found := s.objects[r.PathValue("id")]
	if found == nil {
		missing(w)
		return
	}
	found["status"], found["ended_at"] = "canceled", time.Now().Unix()
	answer(w, http.StatusOK, found)
}

func (s *Server) listInvoicePayments(w http.ResponseWriter, r *http.Request) {
	matching := []any{}
	for _, stored := range s.objects {
		payment, _ := stored["payment"].(object)
		if payment != nil && payment["payment_intent"] == r.Form.Get("payment[payment_intent]") {
			matching = append(matching, stored)
		}
	}
	answer(w, http.StatusOK, object{"object": "list", "url": "/v1/invoice_payments", "has_more": false, "data": matching})
}

func (s *Server) show(w http.ResponseWriter, r *http.Request) {
	found := s.objects[r.PathValue("id")]
	if found == nil {
		missing(w)
		return
	}
	answer(w, http.StatusOK, found)
}

func (s *Server) id(kind string) string {
	s.count++
	return fmt.Sprintf("%s_%s", kind, strconv.Itoa(s.count))
}

func clone(source object) object {
	copied := make(object, len(source))
	for key, value := range source {
		copied[key] = value
	}
	return copied
}

func missing(w http.ResponseWriter) {
	answer(w, http.StatusNotFound, object{"error": object{"type": "invalid_request_error", "code": "resource_missing", "message": "No such object"}})
}

func answer(w http.ResponseWriter, status int, body object) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
