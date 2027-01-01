# client

The Go client for Edgescale's products. It's for your backend:

- **billing, OTP, OCR, scan and CRM** take your project's platform key
- **auth's server API** takes a server app's secret, or the key with auth access

```bash
go get github.com/edgescaleDev/client
```

It needs Go 1.26 or newer. Versions are `v0.x` until the API is called stable, so a minor version may change it.

## A first call

```go
c, err := client.New("k3x9m2q7pa", client.WithKey(os.Getenv("EDGESCALE_KEY")))
if err != nil {
	return err
}
plans, err := client.Decode[[]billing.Plan](c.Billing.ListPlans(ctx, nil))
```

`k3x9m2q7pa` is the project's uid, from its Settings in the dashboard. Every call goes to the project's own host:
`{uid}.projects.apisdomain.dev` for billing, OTP, OCR, scan and CRM, and `{uid}.auth.apisdomain.dev` for auth.

Each product is a package generated from its public spec, in [`spec/`](spec): `billing`, `otp`, `ocr`, `scan`, `crm` and `auth`. Their calls
return an `*http.Response`. `client.Decode` reads the answer into the type you name, or returns an `*client.Error`.

## Keys and staging

- **A project is one environment.** Build and test against a second project, such as staging, with its own uid and
  keys.
- **A test key, `eds_ak_test_…`,** is for a product's test mode, such as OTP's test numbers. Billing, OCR, scan and CRM
  have no test mode, and refuse one with a 403.

## A workspace's key

Billing and the CRM for a workspace at `biz.edgescale.dev` take one of the workspace's API keys, made in its
settings with access to the app, and no uid: the key says which workspace it's for.

```go
b, err := client.NewBiz(client.WithKey(os.Getenv("EDGESCALE_KEY")))
if err != nil {
	return err
}
plans, err := client.Decode[[]billing.Plan](b.Billing.ListPlans(ctx, nil))
contacts, err := client.Decode[[]crm.Record](b.CRM.ListRecords(ctx, "contacts", nil))
```

Every call goes to `api.biz.edgescale.dev`. The calls and their types are the same as a project's: only the
constructor differs. An environment, such as staging, is a workspace of its own, with its own keys. A workspace's
CRM is made on its first call, with the five standard objects.

## OCR

OCR reads an image or a PDF and answers a prompt about it. Send an `https` URL to the file, such as a presigned one:

```go
res, err := client.Decode[ocr.ExtractResult](c.OCR.Extract(ctx, ocr.ExtractRequest{
	Url:    presignedURL,
	Prompt: "The invoice number and the total",
}))
```

Or the file itself, as a form:

```go
var body bytes.Buffer
form := multipart.NewWriter(&body)
part, err := form.CreateFormFile("file", "invoice.pdf")
if err != nil {
	return err
}
part.Write(pdf)
form.WriteField("prompt", "The invoice number and the total")
form.Close()
res, err := client.Decode[ocr.ExtractResult](c.OCR.ExtractWithBody(ctx, form.FormDataContentType(), &body))
```

The answer is `res.Text`, or `res.Fields` when the request has a `schema`. The [OCR guide](https://docs.edgescale.dev/ocr)
has the schema, webhooks and errors.

## Scan

Scan checks a file for malware with ClamAV, and answers in the same request, within 90 seconds. Send the file itself,
as the body, up to 100,000,000 bytes:

```go
f, err := os.Open("upload.pdf")
if err != nil {
	return err
}
defer f.Close()
res, err := client.Decode[scan.Scan](c.Scan.ScanFileWithBody(ctx, "application/octet-stream", f))
```

Or an `https` URL to it, such as a presigned one, which is downloaded and never stored:

```go
res, err := client.Decode[scan.Scan](c.Scan.ScanUrl(ctx, scan.ScanUrl{Url: presignedURL}))
```

`res.Status` is `scan.StatusClean`, `scan.StatusInfected` with the signature in `res.Virus`, or
`scan.StatusNotScanned` when the scan couldn't finish, such as an encrypted archive: treat that as not clean. A third
scan at once from the project is a `429` with `RetryAfter`. Each scan leaves a record for 90 days, by its id
(`GetScan`) or the file's SHA-256 (`ListScans`). To test detection, scan the
[EICAR test file](https://www.eicar.org/download-anti-malware-testfile/).

## CRM

CRM keeps the project's contacts, companies, deals, notes and tasks, and the relations between them. A record is
`crm.Record`: its `Id` and times, and every field of its object by name, custom ones included, through `Get`:

```go
phones := crm.Filter{"phones": "+9647701234567"}
contacts, err := client.Decode[[]crm.Record](c.CRM.ListRecords(ctx, "contacts", &crm.ListRecordsParams{Filter: &phones}))
if len(contacts) > 0 {
	name, _ := contacts[0].Get("first_name")
}
```

A record's values are a map of its fields by name. A field the object hasn't is a `422`, and a contact's email or a
company's domain another record has is a `409`:

```go
rec, err := client.Decode[crm.Record](c.CRM.CreateRecord(ctx, "contacts", crm.CreateRecordJSONRequestBody{
	"first_name": "Ali",
	"emails":     []string{"ali@example.com"},
	"tier":       "gold", // a custom field
}))
```

`ListRecordsParams` also takes `Where`: conditions such as `stage[in]:["new","customer"]`, joined by `and(…)` and
`or(…)`. It takes `Sort`, up to three fields, each with `-` for descending, and `Q`, a search of text, emails, phones
and links. `GroupRecords` counts records by a select, a yes/no or a relation. `crm.Match` makes a create an upsert by
a unique field: a live record with that value is updated, `200`, and with none it's made, `201`. `BatchRecords` sends
up to 100 records and answers each one on its own. With `DryRun`, it only checks them:

```go
where, sort := "and(due_at[lte]:2026-12-21T09:00:00Z,status[neq]:done)", "due_at"
overdue, err := client.Decode[[]crm.Record](c.CRM.ListRecords(ctx, "tasks", &crm.ListRecordsParams{Where: &where, Sort: &sort}))

company, err := client.Decode[crm.Record](c.CRM.CreateRecord(ctx, "companies", crm.CreateRecordJSONRequestBody{
	"name":        "Basra Dates",
	"external_id": "t-1", // a unique custom field
}, crm.Match("external_id")))
```

`GroupRecords` also sums each group's records, with `Sum`, a currency or number field, and without `By` it sums them all.
Amounts are decimal strings, and currencies are never added together. `FunnelRecords` answers how many records ever
reached each step of a select, and in how many days:

```go
sum := "amount"
byStage, err := client.Decode[[]crm.Group](c.CRM.GroupRecords(ctx, "deals", &crm.GroupRecordsParams{By: "stage", Sum: &sum}))
sales, err := client.Decode[[]crm.Step](c.CRM.FunnelRecords(ctx, "deals", &crm.FunnelRecordsParams{By: "stage", Steps: "[new,customer]"}))
```

A follow-up makes a task on each of its days, for every contact, company or deal that matches its `While`, until it no
longer matches. `ListFollowUps`, `ReplaceFollowUp` and `RemoveFollowUp` manage them:

```go
deals := crm.FollowUpSettingsObjectDeals
followUp, err := client.Decode[crm.FollowUp](c.CRM.AddFollowUp(ctx, crm.FollowUpSettings{
	Name: "New leads", Object: &deals, While: `stage[eq]:"new"`, At: "10:00", TimeZone: "Asia/Baghdad",
	Steps: []crm.FollowUpStep{{Day: 0, Title: "First call"}, {Day: 3, Title: "Second call"}},
}))
```

`UpdateRecord` changes only the fields it's sent, and `nil` empties one. Deleting a record is soft:
`ListDeletedRecords` and `RestoreRecord` bring it back, and `GetTimeline` answers its history.

`ListObjects` answers the project's objects and their fields. A select's `Choices` are its values, which never change,
and `Labels` maps each to what screens show, so code compares values and shows labels. `AddField` adds a custom field,
and `AddObject` a custom object. `UpdateField` renames a custom field, sets its `Required`, `Unique` and `Default`, and
sends a select's whole new list of choices, each a value or a value with a label. Removing a value that records hold is
a `409`, one error per value, unless `Replace` says where its records go, or `nil` for nowhere:

```go
var payroll, leave crm.Choice
label := "Payroll"
payroll.FromChoice1(crm.Choice1{Value: "payroll", Label: &label})
leave.FromChoice0("leave") // its value is its label
field, err := client.Decode[crm.Field](c.CRM.UpdateField(ctx, "companies", "modules", crm.FieldPatch{
	Choices: &crm.Choices{payroll, leave},
	Replace: &map[string]*string{"time_off": nil},
}))
```

## Auth's server API

```go
c, err := client.New(uid, client.WithServerSecret(os.Getenv("EDGESCALE_SERVER_SECRET")))
user, err := client.Decode[auth.User](c.Auth.AdminGetUser(ctx, id))
```

A server app's secret, `eds_as_…`, is made in the project's Auth tab. The client sends it as the bearer on
`/v1/admin`, and as `Edgescale-Server-Secret` on the routes your backend calls for its users, such as sign-in.

- **Say who you're calling for** with the call's params. Auth records only what you send, never your server's own
  address:

  ```go
  addr := realIP(r) // the person's address, as your server saw it
  tokens, err := client.Decode[auth.Tokens](c.Auth.SignIn(ctx, &auth.SignInParams{EdgescaleClientAddress: &addr}, body))
  ```

- **Or use the platform key,** with auth access set in the dashboard. With no secret, the client sends the key in the
  secret's place:
  - `read` looks a user up, lists their sessions, and searches
  - `write` does the rest, signing a person in included
  - a test key, `eds_ak_test_…`, is refused with a 403: auth has no test mode
- **One client can hold both credentials:** `client.New(uid, client.WithKey(…), client.WithServerSecret(…))`. Auth then
  gets the secret.

## Errors

A failed call is an `*client.Error`, with the status and the answer's errors. Branch on an error's code, never its
message:

```go
var e *client.Error
if errors.As(err, &e) && e.Has(1007) {
	time.Sleep(e.RetryAfter) // too many: 429, with Retry-After
}
```

| Code | Status | What |
|---|---|---|
| 1000 | 500 | our own failure |
| 1001 | 401 | a missing, wrong or revoked key or secret |
| 1002 | 403 | not allowed, such as a key without the access, or a test key where there's no test mode |
| 1003 | 404 | not found |
| 1004 | 400 | a request that can't be read |
| 1005 | 422 | an invalid field |
| 1006 | 409 | a conflict, such as your reference already used for another invoice or payment |
| 1007 | 429 | too many, with `RetryAfter` |
| 1008 | 503 | briefly unavailable, with `RetryAfter` |

A failure from in front of the API, such as a proxy's 502, is an `*client.Error` with no errors.

The client doesn't retry. Pass your own `http.Client` with `client.WithHTTPClient`, with its timeouts and retries.

## Notices and paging

`client.Read` returns the whole answer:
- `Result`
- `Messages`: notices that aren't failures, such as auth's 3000 when it didn't store a header you sent
- `Page`: a list's paging

```go
page := 1
a, err := client.Read[[]billing.Plan](c.Billing.ListPlans(ctx, &billing.ListPlansParams{Page: &page}))
// a.Page.TotalPages is the last page
```

## Webhooks

Billing's and CRM's webhooks to you are [Standard Webhooks](https://www.standardwebhooks.com). Verify them with its Go library,
`github.com/standard-webhooks/standard-webhooks/libraries/go`:

```go
wh, err := standardwebhooks.NewWebhook(os.Getenv("EDGESCALE_WEBHOOK_SECRET"))
// in the handler:
body, _ := io.ReadAll(r.Body)
if err := wh.Verify(body, r.Header); err != nil {
	http.Error(w, "bad signature", http.StatusBadRequest)
	return
}
```

How an endpoint's deliveries are going, and sending one again once your endpoint is fixed, with a workspace's key
(`client.NewBiz`):

```go
eps, err := client.Decode[[]billing.WebhookEndpoint](b.Billing.ListWebhookEndpoints(ctx))
// eps[0].Waiting is how many deliveries the endpoint hasn't accepted yet; eps[0].LastAttempt is what it last answered

waiting := billing.ListWebhookDeliveriesParamsStateWaiting
ds, err := client.Decode[[]billing.WebhookDelivery](b.Billing.ListWebhookDeliveries(ctx, eps[0].Id,
	&billing.ListWebhookDeliveriesParams{State: &waiting}))

d, err := client.Decode[billing.WebhookDelivery](b.Billing.SendWebhookDelivery(ctx, eps[0].Id, ds[0].Event))
// d.State is "delivered" once your endpoint answered 2xx; otherwise d.Status and d.Error say what it answered
```

## The specs

[`spec/`](spec) holds each product's public spec, in OpenAPI 3.0. The packages are generated from them with
`go generate`, so you can generate a client in another language from the same files.

## License

Apache 2.0. See [LICENSE](LICENSE).
