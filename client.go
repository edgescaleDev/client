// Package client calls Edgescale's products from a backend: billing, OTP, OCR,
// scan and CRM with the project's platform key, and auth's server API with a
// server app's secret or the key.
//
//	c, err := client.New("k3x9m2q7pa", client.WithKey(os.Getenv("EDGESCALE_KEY")))
//	plans, err := client.Decode[[]billing.Plan](c.Billing.ListPlans(ctx, nil))
//
// A workspace's billing and CRM, at the keys' host, take one of the
// workspace's API keys and no uid:
//
//	b, err := client.NewBiz(client.WithKey(os.Getenv("EDGESCALE_KEY")))
//	plans, err := client.Decode[[]billing.Plan](b.Billing.ListPlans(ctx, nil))
//
// Each product is a package generated from its public spec, in spec/.
package client

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/edgescaleDev/client/auth"
	"github.com/edgescaleDev/client/billing"
	"github.com/edgescaleDev/client/crm"
	"github.com/edgescaleDev/client/ocr"
	"github.com/edgescaleDev/client/otp"
	"github.com/edgescaleDev/client/scan"
)

// Client is one project's products, each the generated client of its spec.
type Client struct {
	Billing billing.ClientInterface // takes the key
	OTP     otp.ClientInterface     // takes the key
	OCR     ocr.ClientInterface     // takes the key
	Scan    scan.ClientInterface    // takes the key
	CRM     crm.ClientInterface     // takes the key
	Auth    auth.ClientInterface    // takes the server secret, or the key when there's no secret
}

// Option is one of New's settings.
type Option func(*options)

type options struct {
	key, secret, zone string
	hc                *http.Client
}

// WithKey is the project's platform key, eds_ak_…, or eds_ak_test_… for a
// product's test mode. For NewBiz it's one of the workspace's API keys.
func WithKey(key string) Option { return func(o *options) { o.key = key } }

// WithServerSecret is a server app's secret, eds_as_…, from the project's Auth
// tab.
func WithServerSecret(secret string) Option { return func(o *options) { o.secret = secret } }

// WithZone is the zone under the project's hosts: apisdomain.dev unless set,
// and dev.edgescale.dev for dev. For NewBiz it's the zone under the keys'
// host: edgescale.dev unless set, and dev.edgescale.dev for dev.
func WithZone(zone string) Option { return func(o *options) { o.zone = zone } }

// WithHTTPClient sends every call through hc, http.DefaultClient unless set;
// nil keeps the default. Its timeouts and retries are the caller's.
func WithHTTPClient(hc *http.Client) Option {
	return func(o *options) {
		if hc != nil {
			o.hc = hc
		}
	}
}

// New is a client for one project, by its uid. It needs a key, a server
// secret, or both.
func New(uid string, opts ...Option) (*Client, error) {
	o := &options{zone: "apisdomain.dev", hc: http.DefaultClient}
	for _, opt := range opts {
		opt(o)
	}
	if o.key == "" && o.secret == "" {
		return nil, errors.New("client: New needs WithKey, WithServerSecret, or both")
	}
	if uid == "" || strings.Trim(uid, "abcdefghijklmnopqrstuvwxyz0123456789") != "" {
		return nil, errors.New("client: " + uid + " isn't a project's uid")
	}
	projects := "https://" + uid + ".projects." + o.zone
	b, err := billing.NewClient(projects, billing.WithHTTPClient(o.hc), billing.WithRequestEditorFn(o.bearer))
	if err != nil {
		return nil, err
	}
	t, err := otp.NewClient(projects, otp.WithHTTPClient(o.hc), otp.WithRequestEditorFn(o.bearer))
	if err != nil {
		return nil, err
	}
	r, err := ocr.NewClient(projects, ocr.WithHTTPClient(o.hc), ocr.WithRequestEditorFn(o.bearer))
	if err != nil {
		return nil, err
	}
	s, err := scan.NewClient(projects, scan.WithHTTPClient(o.hc), scan.WithRequestEditorFn(o.bearer))
	if err != nil {
		return nil, err
	}
	m, err := crm.NewClient(projects, crm.WithHTTPClient(o.hc), crm.WithRequestEditorFn(o.bearer))
	if err != nil {
		return nil, err
	}
	a, err := auth.NewClient("https://"+uid+".auth."+o.zone, auth.WithHTTPClient(o.hc), auth.WithRequestEditorFn(o.auth))
	if err != nil {
		return nil, err
	}
	return &Client{Billing: b, OTP: t, OCR: r, Scan: s, CRM: m, Auth: a}, nil
}

// Biz is one workspace's apps at the keys' host, each the generated client of
// its spec.
type Biz struct {
	Billing billing.ClientInterface // takes the key
	CRM     crm.ClientInterface     // takes the key
}

// NewBiz is a client for the workspace a key is for, at the keys' host:
// api.biz.edgescale.dev, or api.biz.{zone} with WithZone. It needs WithKey and
// takes no uid: the key says which workspace it's for.
func NewBiz(opts ...Option) (*Biz, error) {
	o := &options{zone: "edgescale.dev", hc: http.DefaultClient}
	for _, opt := range opts {
		opt(o)
	}
	if o.key == "" {
		return nil, errors.New("client: NewBiz needs WithKey")
	}
	host := "https://api.biz." + o.zone
	b, err := billing.NewClient(host, billing.WithHTTPClient(o.hc), billing.WithRequestEditorFn(o.bearer))
	if err != nil {
		return nil, err
	}
	m, err := crm.NewClient(host, crm.WithHTTPClient(o.hc), crm.WithRequestEditorFn(o.bearer))
	if err != nil {
		return nil, err
	}
	return &Biz{Billing: b, CRM: m}, nil
}

// bearer sends the key, which billing, OTP, OCR, scan and CRM take.
func (o *options) bearer(_ context.Context, r *http.Request) error {
	if o.key != "" {
		r.Header.Set("Authorization", "Bearer "+o.key)
	}
	return nil
}

// auth sends the server secret, or the key when there's no secret: as the
// bearer on the server API, /v1/admin, and as Edgescale-Server-Secret on the
// routes a backend calls for its users, so auth never records the backend's
// own address as a person's.
func (o *options) auth(_ context.Context, r *http.Request) error {
	credential := o.secret
	if credential == "" {
		credential = o.key
	}
	if strings.HasPrefix(r.URL.Path, "/v1/admin/") {
		r.Header.Set("Authorization", "Bearer "+credential)
	} else {
		r.Header.Set("Edgescale-Server-Secret", credential)
	}
	return nil
}
