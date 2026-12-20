package panel

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
)

var sponsorTestNow = time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)

func validSponsor() Sponsor {
	return Sponsor{
		ID:    "acme",
		Name:  "Acme",
		Slots: []string{"dashboard"},
		Until: sponsorTestNow.Add(24 * time.Hour),
		Logo:  "acme.png",
		Link:  "https://acme.example/",
	}
}

func TestActiveSponsorsFilters(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Sponsor)
		kept   bool
	}{
		{"valid", func(*Sponsor) {}, true},
		{"expired", func(s *Sponsor) { s.Until = sponsorTestNow }, false},
		{"not started yet", func(s *Sponsor) { s.From = new(sponsorTestNow.Add(time.Hour)) }, false},
		{"starts exactly now", func(s *Sponsor) { s.From = new(sponsorTestNow) }, true},
		{"enable false with future until", func(s *Sponsor) { s.Enable = new(false) }, false},
		{"enable true without until", func(s *Sponsor) { s.Enable, s.Until = new(true), time.Time{} }, false},
		{"enable true with future until", func(s *Sponsor) { s.Enable = new(true) }, true},
		{"missing id", func(s *Sponsor) { s.ID = "" }, false},
		{"http link", func(s *Sponsor) { s.Link = "http://acme.example/" }, false},
		{"javascript link", func(s *Sponsor) { s.Link = "javascript:alert(1)" }, false},
		{"only unknown slots", func(s *Sponsor) { s.Slots = []string{"subpage"} }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sp := validSponsor()
			tc.mutate(&sp)
			got := activeSponsors(&SponsorList{Sponsors: []Sponsor{sp}}, sponsorTestNow)
			if kept := len(got.Sponsors) == 1; kept != tc.kept {
				t.Fatalf("kept = %v, want %v", kept, tc.kept)
			}
		})
	}
}

func TestActiveSponsorsLogoName(t *testing.T) {
	cases := []struct{ logo, want string }{
		{"acme.png", "/sponsors/logo/acme.png"},
		{"VPS.png", "/sponsors/logo/VPS.png"},
		{"../x.png", ""},
		{"https://evil.example/x.png", ""},
		{"..png", ""},
		{"logo.svg", ""},
		{"", ""},
	}
	for _, tc := range cases {
		t.Run(tc.logo, func(t *testing.T) {
			sp := validSponsor()
			sp.Logo = tc.logo
			got := activeSponsors(&SponsorList{Sponsors: []Sponsor{sp}}, sponsorTestNow)
			if len(got.Sponsors) != 1 {
				t.Fatalf("sponsor dropped for logo %q; want it kept", tc.logo)
			}
			if got.Sponsors[0].Logo != tc.want {
				t.Errorf("logo = %q, want %q", got.Sponsors[0].Logo, tc.want)
			}
		})
	}
}

func TestActiveSponsorsResolvesLogoAndSlots(t *testing.T) {
	sp := validSponsor()
	sp.Slots = []string{"subpage", "sidebar", "login"}
	got := activeSponsors(&SponsorList{Contact: "javascript:x", Sponsors: []Sponsor{sp}}, sponsorTestNow)
	if len(got.Sponsors) != 1 {
		t.Fatalf("got %d sponsors, want 1", len(got.Sponsors))
	}
	if want := "/sponsors/logo/acme.png"; got.Sponsors[0].Logo != want {
		t.Errorf("logo = %q, want %q", got.Sponsors[0].Logo, want)
	}
	if s := got.Sponsors[0].Slots; len(s) != 1 || s[0] != "login" {
		t.Errorf("slots = %v, want [login]", s)
	}
	if got.Contact != "" {
		t.Errorf("contact = %q, want empty for non-https", got.Contact)
	}
}

func setupSponsorServer(t *testing.T, body string) *atomic.Int32 {
	t.Helper()
	t.Setenv("XUI_DB_FOLDER", t.TempDir())
	dbtest.InitDB(t, config.GetDBPath())

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		isLogo := strings.HasPrefix(r.URL.Path, "/media/")
		if (isLogo && failSponsorLogos.Load()) || (!isLogo && failSponsorList.Load()) {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/media/many") {
			_, _ = w.Write(pngMagic)
			return
		}
		switch r.URL.Path {
		case "/media/acme.png":
			_, _ = w.Write(pngMagic)
		case "/media/fake.png":
			_, _ = w.Write([]byte("<svg onload=alert(1)>"))
		default:
			_, _ = w.Write([]byte(body))
		}
	}))
	t.Cleanup(srv.Close)

	prevURL, prevBase, prevNow := sponsorsURL, sponsorLogoBase, sponsorNow
	sponsorsURL, sponsorLogoBase = srv.URL+"/sponsors.json", srv.URL+"/media/"
	resetSponsorCache()
	t.Cleanup(func() {
		sponsorsURL, sponsorLogoBase, sponsorNow = prevURL, prevBase, prevNow
		failSponsorList.Store(false)
		failSponsorLogos.Store(false)
		resetSponsorCache()
	})
	return &hits
}

var failSponsorList, failSponsorLogos atomic.Bool

func resetSponsorCache() {
	sponsorsMu.Lock()
	defer sponsorsMu.Unlock()
	sponsorsRaw, sponsorsErr, sponsorsRetryAt = nil, nil, time.Time{}
	logosMu.Lock()
	defer logosMu.Unlock()
	logos = map[string]sponsorLogo{}
}

var pngMagic = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

// Sponsor placements are disabled in this build: GetSponsors must never fetch
// or return paid sponsor ads, whatever the remote sponsors.json contains.
func TestGetSponsorsDisabledReturnsEmpty(t *testing.T) {
	hits := setupSponsorServer(t, `{"sponsors":[{"id":"webdade","slots":["login","dashboard","page"],
		"until":"2099-01-01T00:00:00Z","link":"https://webdade.example/"}]}`)
	svc := &PanelService{}
	got, err := svc.GetSponsors()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sponsors) != 0 {
		t.Fatalf("GetSponsors() = %+v; want no sponsors", got)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("remote hits = %d, want 0 (sponsors must not be fetched)", n)
	}
}

func TestGetSponsorLogoDisabled(t *testing.T) {
	hits := setupSponsorServer(t, `{"sponsors":[{"id":"webdade","slots":["login"],
		"until":"2099-01-01T00:00:00Z","link":"https://webdade.example/","logo":"acme.png"}]}`)
	svc := &PanelService{}
	if _, _, err := svc.GetSponsorLogo("acme.png"); !errors.Is(err, ErrSponsorLogoUnknown) {
		t.Fatalf("GetSponsorLogo(acme.png) err = %v, want ErrSponsorLogoUnknown", err)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("remote hits = %d, want 0 (logos must not be fetched)", n)
	}
}
