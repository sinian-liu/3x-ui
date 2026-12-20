package panel

import (
	"errors"
	"testing"
	"time"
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

// The panel's own sponsor placement: GetSponsors returns the 37VPS entry
// linking to https://www.1373737.xyz/, and its logo is the embedded image.
func TestGetSponsorsReturns37VPS(t *testing.T) {
	svc := &PanelService{}
	got, err := svc.GetSponsors()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sponsors) != 1 {
		t.Fatalf("GetSponsors() = %+v; want exactly one sponsor", got)
	}
	sp := got.Sponsors[0]
	if sp.ID != "37vps" || sp.Link != "https://www.1373737.xyz/" {
		t.Fatalf("sponsor = %+v; want 37vps linking to https://www.1373737.xyz/", sp)
	}
	if sp.Logo != "/sponsors/logo/37vps.png" {
		t.Fatalf("logo = %q, want /sponsors/logo/37vps.png", sp.Logo)
	}
	for _, slot := range []string{"login", "dashboard", "page"} {
		found := false
		for _, got := range sp.Slots {
			if got == slot {
				found = true
			}
		}
		if !found {
			t.Fatalf("slots = %v, want %q included", sp.Slots, slot)
		}
	}
	if sp.Title["zh-CN"] != "37VPS主机评测" {
		t.Fatalf("title zh-CN = %q, want 37VPS主机评测", sp.Title["zh-CN"])
	}
}

func TestGetSponsorLogo37VPS(t *testing.T) {
	svc := &PanelService{}
	data, contentType, err := svc.GetSponsorLogo("37vps.png")
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "image/png" {
		t.Fatalf("content type = %q, want image/png", contentType)
	}
	if len(data) < 8 || string(data[:8]) != "\x89PNG\r\n\x1a\n" {
		t.Fatalf("logo bytes do not start with PNG magic: %q", data[:min(8, len(data))])
	}
	if _, _, err := svc.GetSponsorLogo("acme.png"); !errors.Is(err, ErrSponsorLogoUnknown) {
		t.Fatalf("GetSponsorLogo(acme.png) err = %v, want ErrSponsorLogoUnknown", err)
	}
	if _, _, err := svc.GetSponsorLogo("../secret.png"); !errors.Is(err, ErrSponsorLogoUnknown) {
		t.Fatalf("GetSponsorLogo(../secret.png) err = %v, want ErrSponsorLogoUnknown", err)
	}
}
