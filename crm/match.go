package crm

import (
	"context"
	"net/http"
)

// Match makes CreateRecord an upsert by field, a unique field the values
// send: a live record with that value takes the values as a JSON merge patch
// and answers 200, and with none the record is made, 201. Two upserts of one
// value at once make one record.
//
//	c.CRM.CreateRecord(ctx, "companies", values, crm.Match("external_id"))
func Match(field string) RequestEditorFn {
	return func(_ context.Context, req *http.Request) error {
		q := req.URL.Query()
		q.Set("match", field)
		req.URL.RawQuery = q.Encode()
		return nil
	}
}
