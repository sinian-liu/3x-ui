package panel

import (
	_ "embed"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Sponsor is one placement shown in the panel's sponsor slots.
type Sponsor struct {
	ID     string            `json:"id" example:"acme-2026-10"`
	Name   string            `json:"name" example:"Acme VPS"`
	Enable *bool             `json:"enable,omitempty" example:"true"`
	Slots  []string          `json:"slots"`
	From   *time.Time        `json:"from,omitempty" example:"2026-10-01T00:00:00Z"`
	Until  time.Time         `json:"until" example:"2026-11-01T00:00:00Z"`
	Logo   string            `json:"logo,omitempty" example:"/sponsors/logo/acme.png"`
	Title  map[string]string `json:"title"`
	Text   map[string]string `json:"text"`
	Link   string            `json:"link" example:"https://acme.example/?utm_source=3x-ui"`
}

// SponsorList is the active sponsor set plus an optional contact link.
type SponsorList struct {
	Contact  string    `json:"contact,omitempty" example:"https://t.me/example"`
	Sponsors []Sponsor `json:"sponsors"`
}

const (
	maxSponsorLogos = 32
	sponsorLogoPath = "/sponsors/logo/"

	// The panel's own sponsor placement (37VPS主机评测). The logo is embedded
	// in the binary and served from /sponsors/logo/, so the panel never
	// fetches sponsor content from a third party.
	sponsor37VPSLogoName = "37vps.png"
	sponsor37VPSLink     = "https://www.1373737.xyz/"
)

//go:embed 37vps-logo.png
var sponsor37VPSLogo []byte

// ErrSponsorLogoUnknown rejects logo names not used by an active sponsor.
var ErrSponsorLogoUnknown = errors.New("unknown sponsor logo")

var (
	sponsorNow = time.Now

	sponsorLogoRe = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*\.(png|webp|jpg)$`)
	sponsorSlots  = map[string]bool{"dashboard": true, "page": true, "login": true}
)

// GetSponsors returns the panel's own sponsor placement: 37VPS主机评测,
// linking to https://www.1373737.xyz/. No remote sponsor feed is fetched.
func (s *PanelService) GetSponsors() (*SponsorList, error) {
	from := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	raw := &SponsorList{
		Sponsors: []Sponsor{
			{
				ID:    "37vps",
				Name:  "37VPS主机评测",
				Slots: []string{"login", "dashboard", "page"},
				From:  &from,
				Until: time.Date(2099, 12, 31, 0, 0, 0, 0, time.UTC),
				Logo:  sponsor37VPSLogoName,
				Title: map[string]string{
					"zh-CN": "37VPS主机评测",
					"zh-TW": "37VPS主機評測",
					"en":    "37VPS Hosting Reviews",
				},
				Text: map[string]string{
					"zh-CN": "VPS 主机评测与推荐",
					"zh-TW": "VPS 主機評測與推薦",
					"en":    "VPS hosting reviews and recommendations",
				},
				Link: sponsor37VPSLink,
			},
		},
	}
	return activeSponsors(raw, sponsorNow()), nil
}

// GetSponsorLogo returns the embedded logo image for a currently active sponsor.
func (s *PanelService) GetSponsorLogo(name string) ([]byte, string, error) {
	// Validated here, not only via list membership, so name can never carry a path or URL.
	if !sponsorLogoRe.MatchString(name) {
		return nil, "", ErrSponsorLogoUnknown
	}
	sponsors, err := s.GetSponsors()
	if err != nil {
		return nil, "", err
	}
	if !sponsors.hasLogo(name) {
		return nil, "", ErrSponsorLogoUnknown
	}
	if name == sponsor37VPSLogoName {
		return sponsor37VPSLogo, "image/png", nil
	}
	return nil, "", ErrSponsorLogoUnknown
}

func (list *SponsorList) hasLogo(name string) bool {
	return slices.ContainsFunc(list.Sponsors, func(sp Sponsor) bool { return sp.Logo == sponsorLogoPath+name })
}

func activeSponsors(raw *SponsorList, now time.Time) *SponsorList {
	out := &SponsorList{Sponsors: []Sponsor{}}
	if raw == nil {
		return out
	}
	if strings.HasPrefix(raw.Contact, "https://") {
		out.Contact = raw.Contact
	}
	logoNames := map[string]bool{}
	for _, sp := range raw.Sponsors {
		// A missing enable counts as on, so a forgotten field never hides a paid slot.
		disabled := sp.Enable != nil && !*sp.Enable
		notStarted := sp.From != nil && now.Before(*sp.From)
		if disabled || notStarted || sp.ID == "" || !now.Before(sp.Until) || !strings.HasPrefix(sp.Link, "https://") {
			continue
		}
		slots := make([]string, 0, len(sp.Slots))
		for _, slot := range sp.Slots {
			if sponsorSlots[slot] {
				slots = append(slots, slot)
			}
		}
		if len(slots) == 0 {
			continue
		}
		// A bad or surplus logo name drops only the logo; the paid slot renders with its initial.
		// Every name kept here becomes one cached image, so the list must not decide how many.
		if sponsorLogoRe.MatchString(sp.Logo) && (logoNames[sp.Logo] || len(logoNames) < maxSponsorLogos) {
			logoNames[sp.Logo] = true
			sp.Logo = sponsorLogoPath + sp.Logo
		} else {
			sp.Logo = ""
		}
		sp.Slots = slots
		out.Sponsors = append(out.Sponsors, sp)
	}
	return out
}
