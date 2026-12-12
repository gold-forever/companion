package server

import (
	"context"
	"net/http"
	"testing"
)

// A newer server's answers carry fields this companion does not know: each call reads them as it reads an
// answer without them.
func TestAnswersWithFieldsTheCompanionDoesNotKnowAreReadAsBefore(t *testing.T) {
	ctx := context.Background()
	const extra = `"zzFuture":{"n":1,"list":["x"]}`

	c, _, _ := server(t, http.StatusOK, `{"status":"imported","problems":2,"saves":7,`+extra+`}`, nil)
	if a, err := c.Upload(ctx, []byte("GoldForeverDB = {}")); err != nil || a.Status != StatusImported || a.Saves != 7 {
		t.Errorf("Upload = %+v, %v", a, err)
	}
	c, _, _ = server(t, http.StatusOK, `{"publicName":"Goldsmith","battleTag":"Goldsmith#1234",`+extra+`}`, nil)
	if a, err := c.Account(ctx); err != nil || a.PublicName != "Goldsmith" || a.BattleTag != "Goldsmith#1234" {
		t.Errorf("Account = %+v, %v", a, err)
	}
	c, _, _ = server(t, http.StatusOK, `{"version":"v0.2.0","url":"https://github.com/gold-forever/companion/releases/tag/v0.2.0",`+extra+`}`, nil)
	if r, err := c.Latest(ctx); err != nil || r.Version != "v0.2.0" {
		t.Errorf("Latest = %+v, %v", r, err)
	}
	c, _, _ = server(t, http.StatusOK, `{"device_code":"dc","user_code":"BCDF-GHJK","expires_in":600,"interval":5,`+extra+`}`, nil)
	if d, err := c.StartLink(ctx, "pc"); err != nil || d.DeviceCode != "dc" || d.UserCode != "BCDF-GHJK" {
		t.Errorf("StartLink = %+v, %v", d, err)
	}
	c, _, _ = server(t, http.StatusOK, `{"access_token":"gf_new","token_type":"Bearer",`+extra+`}`, nil)
	if token, verdict, err := c.pollToken(ctx, "dc"); err != nil || token != "gf_new" || verdict != "" {
		t.Errorf("pollToken = %q, %q, %v", token, verdict, err)
	}
}
